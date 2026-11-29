package mcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/nlink-jp/mcptool"

	"github.com/nlink-jp/abuse-lookup/internal/abuseipdb"
)

// usageMarkdown is the operating manual returned by the get_usage tool. Its
// coherence with the real tools/results is pinned by usage_test.go.
//
//go:embed usage.md
var usageMarkdown string

// Instructions is the hint a client receives when it opens the server (the MCP
// `instructions` field, in initialize or server/discover) that makes get_usage discoverable and steers clients away from common
// errors.
const Instructions = "abuse-lookup checks IP reputation via the AbuseIPDB API (online; an API key must be configured). " +
	"Results are cached locally with a TTL, so repeated check_ip calls do not re-spend the daily quota. " +
	"get_reports returns one page inline; walk large report sets with page / per_page. " +
	"The daily free quota is limited (1000 checks); a rate-limit error means wait for the daily reset. " +
	"Call get_usage for the full tool reference and error-recovery table."

// obj builds a tool's input schema. Every schema goes through here so that
// org ADR-021 §10's `additionalProperties: false` is set once instead of being
// remembered per tool — the next tool added gets the closed schema for free.
func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// toolsList returns the advertised tool set with JSON Schema for each input.
func toolsList() []map[string]any {
	strArray := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	return []map[string]any{
		{
			"name":        "get_usage",
			"description": "Return this server's operating manual (markdown): the tools, the caching model, pagination, rate limits, and the error-recovery table. Call it once before first use.",
			"inputSchema": obj(map[string]any{}),
		},
		{
			"name": "check_ip",
			"description": "Check the AbuseIPDB reputation (abuse confidence score, country, ISP, usage type, report counts, last-reported date) of one or more IP addresses. " +
				"Results are served from a local TTL cache when fresh; pass refresh=true to force a live lookup.",
			"inputSchema": obj(map[string]any{
				"ip":      map[string]any{"type": "string", "description": "A single IPv4 or IPv6 address."},
				"ips":     strArray,
				"max_age": map[string]any{"type": "integer", "description": "Report look-back window in days (default 90)."},
				"verbose": map[string]any{"type": "boolean", "description": "Include recent report details in each result."},
				"refresh": map[string]any{"type": "boolean", "description": "Ignore the cache and re-fetch from the API."},
			}),
		},
		{
			"name": "get_reports",
			"description": "Fetch one page of the individual abuse reports for a single IP. " +
				"The page is always returned inline, together with its metadata (total, page, count, has_next_page). " +
				"Pagination is caller-driven via page / per_page: keep a page small enough for your context and walk large report sets with page.",
			"inputSchema": obj(map[string]any{
				"ip":       map[string]any{"type": "string", "description": "A single IPv4 or IPv6 address (required)."},
				"max_age":  map[string]any{"type": "integer", "description": "Report look-back window in days (default 90)."},
				"page":     map[string]any{"type": "integer", "description": "1-based page number (default 1)."},
				"per_page": map[string]any{"type": "integer", "description": "Reports per page (default 25)."},
			}, "ip"),
		},
		{
			"name":        "cache_status",
			"description": "Report the local cache directory, TTL, and how many cached reputation entries exist (and how many are still fresh).",
			"inputSchema": obj(map[string]any{}),
		},
	}
}

// register adds every tool of toolsList to ms, in order, each with its
// arguments decoded by mcptool before the handler runs (ADR-0002).
func (s *server) register(ms *mcptool.Server) error {
	handlers := map[string]func(t mcptool.Tool) error{
		"get_usage": func(t mcptool.Tool) error {
			return mcptool.AddNoArgs(ms, t, func(context.Context) (any, error) { return mcptool.Text(usageMarkdown), nil })
		},
		"check_ip":    func(t mcptool.Tool) error { return mcptool.Add(ms, t, s.toolCheckIP) },
		"get_reports": func(t mcptool.Tool) error { return mcptool.Add(ms, t, s.toolGetReports) },
		"cache_status": func(t mcptool.Tool) error {
			return mcptool.AddNoArgs(ms, t, func(context.Context) (any, error) { return s.toolCacheStatus() })
		},
	}
	for _, def := range toolsList() {
		name, _ := def["name"].(string)
		desc, _ := def["description"].(string)
		schema, err := json.Marshal(def["inputSchema"])
		if err != nil {
			return fmt.Errorf("tool %s: %w", name, err)
		}
		add, ok := handlers[name]
		if !ok {
			return fmt.Errorf("tool %s has no handler", name)
		}
		if err := add(mcptool.Tool{Name: name, Description: desc, InputSchema: schema}); err != nil {
			return fmt.Errorf("tool %s: %w", name, err)
		}
	}
	return nil
}

// checkEntry embeds the reputation result so its fields inline into the JSON;
// on error the embedded pointer is nil and only input/error appear.
type checkEntry struct {
	Input  string `json:"input"`
	Error  string `json:"error,omitempty"`
	Cached bool   `json:"cached"`
	*abuseipdb.CheckResult
}

// checkIPArgs are check_ip's arguments; their names are its schema's.
type checkIPArgs struct {
	IP      string   `json:"ip"`
	IPs     []string `json:"ips"`
	MaxAge  *int     `json:"max_age"`
	Verbose bool     `json:"verbose"`
	Refresh bool     `json:"refresh"`
}

func (s *server) toolCheckIP(ctx context.Context, a checkIPArgs) (any, error) {
	inputs := a.IPs
	if a.IP != "" {
		inputs = append([]string{a.IP}, inputs...)
	}
	if len(inputs) == 0 {
		return nil, mcptool.NewError(mcptool.CodeMissingArgument, "provide 'ip' (string) or 'ips' (array of strings)").With("one_of", []string{"ip", "ips"})
	}
	maxAge := 90
	if a.MaxAge != nil && *a.MaxAge >= 1 {
		maxAge = *a.MaxAge
	}

	entries := make([]checkEntry, 0, len(inputs))
	for _, in := range inputs {
		outcome, err := s.e.Check(ctx, in, maxAge, a.Verbose, a.Refresh)
		if err != nil {
			if errors.Is(err, abuseipdb.ErrRateLimited) {
				return nil, mcptool.NewError(CodeRateLimited, rateLimitedMessage)
			}
			entries = append(entries, checkEntry{Input: in, Error: err.Error()})
			continue
		}
		entries = append(entries, checkEntry{Input: in, Cached: outcome.FromCache, CheckResult: outcome.Result})
	}
	return entries, nil
}

// reportsEntry is one page of reports, always inline. The caller bounds the
// size with per_page and walks the rest with page — the server never spills to
// a file, so it works against a client with no filesystem of its own.
type reportsEntry struct {
	Input       string             `json:"input"`
	Total       int                `json:"total"`
	Page        int                `json:"page"`
	Count       int                `json:"count"`
	PerPage     int                `json:"per_page"`
	HasNextPage bool               `json:"has_next_page"`
	Reports     []abuseipdb.Report `json:"reports"`
}

// getReportsArgs are get_reports' arguments; their names are its schema's.
// ip is required: mcptool refuses a call without it.
type getReportsArgs struct {
	IP      string `json:"ip"`
	MaxAge  *int   `json:"max_age"`
	Page    *int   `json:"page"`
	PerPage *int   `json:"per_page"`
}

func (s *server) toolGetReports(ctx context.Context, a getReportsArgs) (any, error) {
	if a.IP == "" {
		return nil, mcptool.NewError(mcptool.CodeInvalidArguments, "provide 'ip' (a single IP address)").With("argument", "ip")
	}
	if _, err := netip.ParseAddr(a.IP); err != nil {
		return nil, mcptool.Errorf(mcptool.CodeInvalidArguments, "invalid IP address %q", a.IP).With("argument", "ip")
	}
	maxAge := 90
	if a.MaxAge != nil && *a.MaxAge >= 1 {
		maxAge = *a.MaxAge
	}
	page, perPage := 1, 25
	if a.Page != nil && *a.Page >= 1 {
		page = *a.Page
	}
	if a.PerPage != nil && *a.PerPage >= 1 {
		perPage = *a.PerPage
	}
	outcome, err := s.e.Reports(ctx, a.IP, maxAge, page, perPage)
	if err != nil {
		return nil, apiError(err)
	}
	pg := outcome.Page
	e := reportsEntry{
		Input: a.IP, Total: pg.Total, Page: pg.Page, Count: pg.Count,
		PerPage: pg.PerPage, HasNextPage: pg.NextPageURL != "",
	}
	e.Reports = pg.Results
	return []reportsEntry{e}, nil
}

func (s *server) toolCacheStatus() (any, error) {
	c := s.e.Cache()
	recs, err := c.List()
	if err != nil {
		return nil, mcptool.NewError(CodeCacheError, "cache unreadable: "+err.Error())
	}
	fresh := 0
	for _, r := range recs {
		if c.Fresh(r) {
			fresh++
		}
	}
	return map[string]any{
		"cache_dir": c.Dir(),
		"ttl":       c.TTL().String(),
		"entries":   len(recs),
		"fresh":     fresh,
	}, nil
}

// rateLimitedMessage is the rate_limited error's text, as it always was.
const rateLimitedMessage = "AbuseIPDB daily rate limit exceeded; wait for the daily reset before retrying"

// apiError gives a failed AbuseIPDB request its code. Its message is the
// client's, which never carries the key: the key travels in a header, and the
// request URL holds only the address and the query.
func apiError(err error) error {
	var ae *abuseipdb.APIError
	switch {
	case errors.Is(err, abuseipdb.ErrRateLimited):
		return mcptool.NewError(CodeRateLimited, rateLimitedMessage)
	case errors.Is(err, abuseipdb.ErrNoKey):
		return mcptool.NewError(CodeNoAPIKey, err.Error())
	case errors.As(err, &ae):
		return mcptool.NewError(CodeAPIError, err.Error())
	default:
		return mcptool.NewError(CodeRequestFailed, err.Error())
	}
}
