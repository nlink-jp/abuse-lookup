package mcp

// The codes of abuse-lookup's tool errors (ADR-0002), beside mcptool's own
// invalid_arguments, missing_argument and internal_error. usage.md's recovery
// table lists every one; usage_test.go pins that.
const (
	CodeRateLimited   = "rate_limited"   // AbuseIPDB's daily quota is spent
	CodeNoAPIKey      = "no_api_key"     // no AbuseIPDB key is configured
	CodeAPIError      = "api_error"      // AbuseIPDB answered with an error status
	CodeRequestFailed = "request_failed" // the request did not complete, or its answer did not decode
	CodeCacheError    = "cache_error"    // the cache directory cannot be read
)
