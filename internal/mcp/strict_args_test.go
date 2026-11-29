package mcp

import (
	"testing"

	"github.com/nlink-jp/mcptool"

	"github.com/nlink-jp/abuse-lookup/internal/abuseipdb"
)

// Org ADR-021 §4, now enforced by mcptool (ADR-0002): every tool refuses an
// argument it does not declare, naming it, and spends no quota on it. Drop a
// misspelt `refresh` and a cached answer reads as a fresh one; drop
// `per_page` and a page sized for someone else's context comes back.
func TestUnknownArgumentIsRefusedByName(t *testing.T) {
	cases := []struct {
		tool  string
		args  string
		field string
	}{
		{"check_ip", `{"ip":"8.8.8.8","refresh_":true}`, "refresh_"},
		{"check_ip", `{"ip":"8.8.8.8","maxage":30}`, "maxage"},
		{"get_reports", `{"ip":"8.8.8.8","perpage":5}`, "perpage"},
		{"cache_status", `{"verbose":true}`, "verbose"},
		{"get_usage", `{"topic":"caching"}`, "topic"},
		// The schema names are lower case; another case is another name.
		{"check_ip", `{"IP":"8.8.8.8"}`, "IP"},
		{"get_reports", `{"ip":"8.8.8.8","Page":2}`, "Page"},
	}
	for _, tc := range cases {
		t.Run(tc.tool+"/"+tc.field, func(t *testing.T) {
			mc := &mockClient{
				check:   &abuseipdb.CheckResult{AbuseConfidenceScore: 100},
				reports: &abuseipdb.ReportsPage{Total: 1, Page: 1, Count: 1, PerPage: 25, Results: makeReports(1)},
			}
			te := toolErr(t, open(t, newEngine(t, mc)), tc.tool, tc.args)
			if te.Code != mcptool.CodeInvalidArguments || te.Details["argument"] != tc.field {
				t.Errorf("%s: %+v, want invalid_arguments naming %q", tc.tool, te, tc.field)
			}
			// The call must not have run: an argument this server does not
			// understand means the caller asked for something else.
			if mc.calls != 0 {
				t.Errorf("%s: the API was called despite the rejected argument", tc.tool)
			}
		})
	}
}

// A wrong-typed argument is refused as malformed — not answered as if it were
// absent — and spends nothing.
func TestMalformedArgumentsAreRefused(t *testing.T) {
	cases := []struct {
		name, tool, args, argument string
	}{
		{"number for string", "check_ip", `{"ip":8}`, "ip"},
		{"string for array", "check_ip", `{"ips":"8.8.8.8"}`, "ips"},
		{"string for boolean", "check_ip", `{"ip":"8.8.8.8","refresh":"yes"}`, "refresh"},
		{"string for integer", "get_reports", `{"ip":"8.8.8.8","page":"2"}`, "page"},
	}
	for _, tc := range cases {
		t.Run(tc.tool+"/"+tc.name, func(t *testing.T) {
			mc := &mockClient{check: &abuseipdb.CheckResult{}, reports: &abuseipdb.ReportsPage{}}
			te := toolErr(t, open(t, newEngine(t, mc)), tc.tool, tc.args)
			if te.Code != mcptool.CodeInvalidArguments || te.Details["argument"] != tc.argument {
				t.Errorf("%s: %+v, want invalid_arguments naming %q", tc.tool, te, tc.argument)
			}
			if mc.calls != 0 {
				t.Errorf("%s: the API was called despite the rejected argument", tc.tool)
			}
		})
	}
}

// An omitted, empty or null arguments object still means none.
func TestOmittedArgumentsStillMeanNone(t *testing.T) {
	cl := open(t, newEngine(t, &mockClient{check: &abuseipdb.CheckResult{}}))
	for _, args := range []string{``, `{}`, `null`} {
		if text, isErr := call(t, cl, "cache_status", args); isErr {
			t.Errorf("cache_status with arguments %q was refused: %s", args, text)
		}
	}
}
