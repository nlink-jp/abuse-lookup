# abuse-lookup MCP — operating manual

This server checks IP reputation via the **AbuseIPDB API v2** (online). An API
key must be configured (`ABUSEIPDB_API_KEY` env var or `[abuseipdb] key` in the
config file). Results are cached locally with a TTL so repeated `check_ip` calls
do not re-spend the daily quota.

The free tier allows **1000 checks/day**; a rate-limit error means the daily
quota is exhausted — wait for the daily reset rather than retrying.

## Tools

### `get_usage`
Returns this manual. No arguments.

### `check_ip`
IP → reputation. Served from the local TTL cache when fresh.
- Arguments: `ip` (string) **or** `ips` (array of strings). At least one required.
  `max_age` (integer, default 90) sets the report look-back window; `verbose`
  (boolean) includes recent report details; `refresh` (boolean) ignores the cache
  and re-fetches.
- Result: a JSON array, one object per input, each with `input`, `cached`, and —
  when the lookup succeeded — `ipAddress`, `abuseConfidenceScore`, `countryCode`,
  `usageType`, `isp`, `domain`, `totalReports`, `numDistinctUsers`,
  `lastReportedAt`, `isWhitelisted`, `isTor`. A failed input comes back as
  `{input, error}`. A rate-limit condition returns a single error result.

### `get_reports`
One page of the individual abuse reports for a single IP.
- Arguments:
  - `ip` (string, **required**): a single IP address.
  - `max_age` (integer, default 90): report look-back window.
  - `page` (integer, default 1) / `per_page` (integer, default 25): pagination,
    caller-driven. Use `has_next_page` in the result to decide whether to request
    the next `page`.
- Result: a JSON array with one object holding `input`, `total`, `page`, `count`,
  `per_page`, `has_next_page`, and `reports` — the whole page, always inline.
  Nothing is written to disk and no path is returned.

### `cache_status`
Reports `cache_dir`, `ttl`, `entries`, and `fresh` (count within the TTL). No
arguments.

## Arguments are strict

Every tool refuses an argument it does not declare, naming it, and an argument
of the wrong type. Errors are JSON — `{"code": …, "message": …, "details": …}`
— with the argument in `details.argument`: `{"code":"invalid_arguments",
"message":"unknown argument \"maxage\"","details":{"argument":"maxage"}}`.
Nothing runs before the arguments decode, so a rejected call spends no quota
and reaches no network — fix the name or the type and call again. This is
the enforcing half of the closed schemas (org ADR-021 §4); a misspelt `refresh`
used to be dropped, which returned a cached answer that read as a fresh one.

## Caching model

`check_ip` results are cached per `(IP, max_age, verbose)` for the configured TTL
(default 12h). A cached result is returned with `cached:true` and does not spend
API quota. Use `refresh:true` to force a live lookup. `get_reports` is **not**
cached — it is a paginated detail fetch.

## Sizing a page

Every report on a page is returned inline; no file is written and no path comes
back. The page size is therefore yours to set: `per_page` bounds one response,
`has_next_page` says whether more exist, and `page` walks them.

If a page is larger than your context can hold, re-request with a smaller
`per_page`. `total` and `count` always reflect the real numbers, so nothing is
silently dropped.

## Recovery table

| Symptom (error `code`, or result) | What it means | What to do |
|---|---|---|
| `invalid_arguments` | An argument this tool does not declare (usually a typo), one of the wrong JSON type, or a `get_reports` `ip` that is empty or not an IP address; `details.argument` names it | Fix that argument and call again. No quota was spent |
| `internal_error` | A failure of the server's own (a result that could not be encoded), not caused by the arguments | Report it; calling again will not help |
| `missing_argument`, `details.one_of` | `check_ip` got neither `ip` nor `ips` | Give one of the arguments named |
| `missing_argument`, `details.argument` | `get_reports` got no `ip` | Give the address |
| `no_api_key` | No key is set | Ask the user to set `ABUSEIPDB_API_KEY` or `[abuseipdb] key` |
| `rate_limited` | The daily rate limit is reached: the 1000/day free quota is used up ("AbuseIPDB daily rate limit exceeded") | Wait for the daily reset; do not retry immediately |
| `api_error` | AbuseIPDB answered with an error status (`HTTP 401`: the key was refused; the message carries AbuseIPDB's own detail) | Fix what the message names; a refused key is the user's to replace |
| `request_failed` | The request did not complete (network, timeout) or its answer did not decode | Retry later |
| `cache_error` | `cache_status` cannot read the cache directory | Ask the user to check the cache directory and its permissions |
| `check_ip` → `{input, error:"invalid IP address …"}` | The input was not a valid IP | Fix the input |
| `check_ip` → `{input, error:"…"}` | That address's lookup failed (no key, the API's error, the network); the others in the batch are answered | Read the error; it is the message the codes above would carry |
| `get_reports` → the response is larger than you can hold | `per_page` was too large for your context | Re-request with a smaller `per_page`; walk the rest with `page` |
| `get_reports` → `has_next_page:true` | More reports exist beyond this page | Request `page+1`; `total` says how many there are in all |
| `check_ip` → `cached:true` | Result came from the local cache | Expected; pass `refresh:true` for a live value |

## Attribution

Data: AbuseIPDB (https://www.abuseipdb.com). Credit AbuseIPDB when you present
results derived from this API. Cached data is local/private and is not
redistributed.
