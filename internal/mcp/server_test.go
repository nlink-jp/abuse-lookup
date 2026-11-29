package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nlink-jp/mcptool"

	"github.com/nlink-jp/abuse-lookup/internal/abuseipdb"
	"github.com/nlink-jp/abuse-lookup/internal/config"
	"github.com/nlink-jp/abuse-lookup/internal/engine"
)

type mockClient struct {
	check   *abuseipdb.CheckResult
	reports *abuseipdb.ReportsPage
	err     error // returned by every call when set
	checks  int
	calls   int
}

func (m *mockClient) Check(_ context.Context, ip string, _ int, _ bool) (*abuseipdb.CheckResult, *abuseipdb.RateLimit, error) {
	m.calls++
	if m.err != nil {
		return nil, nil, m.err
	}
	m.checks++
	r := *m.check
	r.IPAddress = ip
	return &r, &abuseipdb.RateLimit{Remaining: 900}, nil
}

func (m *mockClient) Reports(_ context.Context, _ string, _, _, _ int) (*abuseipdb.ReportsPage, *abuseipdb.RateLimit, error) {
	m.calls++
	if m.err != nil {
		return nil, nil, m.err
	}
	return m.reports, &abuseipdb.RateLimit{Remaining: 900}, nil
}

func makeReports(n int) []abuseipdb.Report {
	out := make([]abuseipdb.Report, n)
	for i := range out {
		out[i] = abuseipdb.Report{
			ReportedAt: "2026-07-10T00:00:00+00:00",
			Comment:    fmt.Sprintf("report %d", i),
			Categories: []int{18},
		}
	}
	return out
}

func newEngine(t *testing.T, mc *mockClient) *engine.Engine {
	t.Helper()
	return newEngineWith(t, mc)
}

// newEngineWith is newEngine over any client.
func newEngineWith(t *testing.T, c abuseipdb.Client) *engine.Engine {
	t.Helper()
	cfg := &config.Config{
		BaseURL:  "https://example.test",
		CacheDir: t.TempDir(),
		CacheTTL: time.Hour,
		APIKey:   "x",
	}
	return engine.New(cfg, c)
}

func TestToolsOverTheProtocol(t *testing.T) {
	mc := &mockClient{
		check:   &abuseipdb.CheckResult{AbuseConfidenceScore: 100, CountryCode: "CN"},
		reports: &abuseipdb.ReportsPage{Total: 2, Page: 1, Count: 2, PerPage: 25, Results: makeReports(2)},
	}
	cl := open(t, newEngine(t, mc))
	if name := cl.Server().Name; name != "abuse-lookup" {
		t.Errorf("serverInfo.name = %q", name)
	}
	if got := cl.Instructions(); got != Instructions || !strings.Contains(got, "get_usage") {
		t.Errorf("instructions = %q, want the package's Instructions", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	list, err := cl.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range list.Tools {
		names = append(names, tl.Name)
	}
	// The listing keeps toolsList's order (get_usage first).
	if got := strings.Join(names, ","); got != "get_usage,check_ip,get_reports,cache_status" {
		t.Errorf("tools = %s", got)
	}
	if text, isErr := call(t, cl, "check_ip", `{"ip":"8.8.8.8"}`); isErr || !strings.Contains(text, `"abuseConfidenceScore":100`) || !strings.Contains(text, `"cached":false`) {
		t.Errorf("check_ip text = %s (isErr=%v)", text, isErr)
	}
	if text, _ := call(t, cl, "get_reports", `{"ip":"8.8.8.8"}`); !strings.Contains(text, `"total":2`) || !strings.Contains(text, `"reports"`) {
		t.Errorf("get_reports text = %s", text)
	}
	if text, _ := call(t, cl, "cache_status", ""); !strings.Contains(text, `"entries":1`) {
		t.Errorf("cache_status text = %s", text)
	}
}

func TestCheckIPCacheAcrossCalls(t *testing.T) {
	mc := &mockClient{check: &abuseipdb.CheckResult{AbuseConfidenceScore: 50}}
	cl := open(t, newEngine(t, mc))
	t1, _ := call(t, cl, "check_ip", `{"ip":"1.2.3.4"}`)
	t2, _ := call(t, cl, "check_ip", `{"ip":"1.2.3.4"}`)
	if !strings.Contains(t1, `"cached":false`) {
		t.Errorf("first call should not be cached: %s", t1)
	}
	if !strings.Contains(t2, `"cached":true`) {
		t.Errorf("second call should be cached: %s", t2)
	}
	if mc.checks != 1 {
		t.Errorf("client Check called %d times, want 1", mc.checks)
	}
}

// One bad address is an entry's error, not the call's.
func TestCheckIPInvalid(t *testing.T) {
	text, isErr := call(t, open(t, newEngine(t, &mockClient{check: &abuseipdb.CheckResult{}})), "check_ip", `{"ip":"not-an-ip"}`)
	if isErr {
		t.Fatalf("per-entry error should not mark whole result as error: %s", text)
	}
	if !strings.Contains(text, `"error"`) || !strings.Contains(text, "not-an-ip") {
		t.Errorf("expected per-entry error: %s", text)
	}
}

// Neither ip nor ips is a missing one-of argument (ADR-0002).
func TestCheckIPRequiresAnAddress(t *testing.T) {
	mc := &mockClient{check: &abuseipdb.CheckResult{}}
	cl := open(t, newEngine(t, mc))
	for _, args := range []string{`{}`, `{"ip":""}`, `{"ips":[]}`} {
		te := toolErr(t, cl, "check_ip", args)
		got, _ := te.Details["one_of"].([]any)
		if te.Code != mcptool.CodeMissingArgument || len(got) != 2 || got[0] != "ip" || got[1] != "ips" || te.Details["argument"] != nil ||
			te.Message != "provide 'ip' (string) or 'ips' (array of strings)" {
			t.Errorf("%s: %+v", args, te)
		}
	}
	if mc.calls != 0 {
		t.Errorf("a refused call reached AbuseIPDB %d times", mc.calls)
	}
}

// get_reports' ip is required by its schema (ADR-0002): left out or null it
// is missing_argument, empty or not an address it is invalid_arguments, all
// naming ip, and none of them reaches AbuseIPDB.
func TestGetReportsRequiresAnAddress(t *testing.T) {
	mc := &mockClient{reports: &abuseipdb.ReportsPage{}}
	cl := open(t, newEngine(t, mc))
	for _, args := range []string{`{}`, `{"ip":null}`, `{"page":2}`} {
		if te := toolErr(t, cl, "get_reports", args); te.Code != mcptool.CodeMissingArgument || te.Details["argument"] != "ip" || te.Message != `missing required argument "ip"` {
			t.Errorf("%s: %+v, want missing_argument naming ip", args, te)
		}
	}
	for _, args := range []string{`{"ip":""}`, `{"ip":"not-an-ip"}`} {
		if te := toolErr(t, cl, "get_reports", args); te.Code != mcptool.CodeInvalidArguments || te.Details["argument"] != "ip" {
			t.Errorf("%s: %+v, want invalid_arguments naming ip", args, te)
		}
	}
	if te := toolErr(t, cl, "get_reports", `{"ip":"not-an-ip"}`); te.Message != `invalid IP address "not-an-ip"` {
		t.Errorf("message = %q, want today's", te.Message)
	}
	if te := toolErr(t, cl, "get_reports", `{"ip":""}`); te.Message != "provide 'ip' (a single IP address)" {
		t.Errorf("message = %q, want today's", te.Message)
	}
	if mc.calls != 0 {
		t.Errorf("a refused call reached AbuseIPDB %d times", mc.calls)
	}
}

// A failed AbuseIPDB request has a code for what failed (ADR-0002); the
// rate limit keeps today's message.
func TestAFailedRequestHasACode(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: daily limit", abuseipdb.ErrRateLimited), CodeRateLimited},
		{abuseipdb.ErrNoKey, CodeNoAPIKey},
		{&abuseipdb.APIError{StatusCode: 401, Detail: "Authentication failed."}, CodeAPIError},
		{errors.New("abuseipdb: request failed: dial tcp: refused"), CodeRequestFailed},
	} {
		te := toolErr(t, open(t, newEngine(t, &mockClient{err: c.err})), "get_reports", `{"ip":"1.2.3.4"}`)
		if te.Code != c.want {
			t.Errorf("%v: %+v, want %s", c.err, te, c.want)
		}
		// The message is today's: the fixed sentence for the rate limit,
		// the client's own error for the rest.
		want := c.err.Error()
		if c.want == CodeRateLimited {
			want = rateLimitedMessage
		}
		if te.Message != want {
			t.Errorf("%s message = %q, want %q", c.want, te.Message, want)
		}
	}
	// check_ip stops on the rate limit — the rest of the batch would spend
	// nothing but fail the same way — and keeps other failures per address.
	if te := toolErr(t, open(t, newEngine(t, &mockClient{err: abuseipdb.ErrRateLimited})), "check_ip", `{"ips":["1.2.3.4","5.6.7.8"]}`); te.Code != CodeRateLimited || te.Message != rateLimitedMessage {
		t.Errorf("check_ip rate limit: %+v", te)
	}
	text, isErr := call(t, open(t, newEngine(t, &mockClient{err: abuseipdb.ErrNoKey})), "check_ip", `{"ip":"1.2.3.4"}`)
	if isErr || !strings.Contains(text, "no API key configured") {
		t.Errorf("check_ip without a key: %s (isErr=%v), want the failure in the entry", text, isErr)
	}
}

// A cache directory that cannot be read is cache_error (ADR-0002).
func TestAnUnreadableCacheIsCacheError(t *testing.T) {
	e := newEngine(t, &mockClient{check: &abuseipdb.CheckResult{}})
	dir := e.Cache().Dir()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if te := toolErr(t, open(t, e), "cache_status", ""); te.Code != CodeCacheError || !strings.HasPrefix(te.Message, "cache unreadable: ") {
		t.Errorf("%+v", te)
	}
}

func TestGetReportsReturnsWholePageInline(t *testing.T) {
	mc := &mockClient{reports: &abuseipdb.ReportsPage{
		Total: 100, Page: 1, Count: 30, PerPage: 30,
		NextPageURL: "/api/v2/reports?page=2", Results: makeReports(30),
	}}
	text, isErr := call(t, open(t, newEngine(t, mc)), "get_reports", `{"ip":"1.2.3.4","per_page":30}`)
	if isErr {
		t.Fatalf("unexpected error: %s", text)
	}
	var entries []struct {
		Total       int                `json:"total"`
		HasNextPage bool               `json:"has_next_page"`
		Reports     []abuseipdb.Report `json:"reports"`
	}
	if err := json.Unmarshal([]byte(text), &entries); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, text)
	}
	e0 := entries[0]
	if len(e0.Reports) != 30 {
		t.Errorf("the whole page must be inline: got %d reports, want 30", len(e0.Reports))
	}
	if e0.Total != 100 || !e0.HasNextPage {
		t.Errorf("page metadata lost: %+v", e0)
	}
	// The server must not have spilled to a file: no path-bearing field
	// may survive, or a client with no filesystem cannot read the result.
	for _, gone := range []string{"reports_file", "truncated", "preview", "workspace"} {
		if strings.Contains(text, gone) {
			t.Errorf("result still carries %q — file mediation was not removed: %s", gone, text)
		}
	}
}

// Paging is what replaces the file: every report must be reachable by
// walking pages, which is the property the file branch used to provide.
func TestGetReportsPagingReachesEveryReport(t *testing.T) {
	all := makeReports(5)
	mc := &mockClient{}
	cl := open(t, newEngine(t, mc))

	seen := map[string]bool{}
	for page := 1; page <= 3; page++ {
		lo := (page - 1) * 2
		hi := lo + 2
		if hi > len(all) {
			hi = len(all)
		}
		mc.reports = &abuseipdb.ReportsPage{
			Total: len(all), Page: page, Count: hi - lo, PerPage: 2,
			Results: all[lo:hi],
		}
		if hi < len(all) {
			mc.reports.NextPageURL = "/api/v2/reports?page=" + fmt.Sprint(page+1)
		}
		text, isErr := call(t, cl, "get_reports", fmt.Sprintf(`{"ip":"1.2.3.4","page":%d,"per_page":2}`, page))
		if isErr {
			t.Fatalf("page %d: %s", page, text)
		}
		var entries []struct {
			Reports []abuseipdb.Report `json:"reports"`
		}
		if err := json.Unmarshal([]byte(text), &entries); err != nil {
			t.Fatalf("page %d unmarshal: %v (%s)", page, err, text)
		}
		for _, r := range entries[0].Reports {
			seen[r.Comment] = true
		}
	}
	if len(seen) != len(all) {
		t.Errorf("paging reached %d of %d reports: %v", len(seen), len(all), seen)
	}
}

func TestGetUsageManual(t *testing.T) {
	text, isErr := call(t, open(t, newEngine(t, &mockClient{check: &abuseipdb.CheckResult{}})), "get_usage", "")
	if isErr || text != usageMarkdown || !strings.Contains(text, "Recovery table") || !strings.Contains(text, "per_page") {
		t.Errorf("get_usage manual incomplete: isErr=%v", isErr)
	}
}

// rawArgs is a call's arguments as raw JSON.
func rawArgs(s string) json.RawMessage { return json.RawMessage(s) }
