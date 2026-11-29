# AGENTS.md — abuse-lookup

## What this is

A CLI + local MCP server that checks IP reputation against the **AbuseIPDB API
v2**. It looks up the abuse confidence score, report history, usage type, and ISP
of an IP, and caches results locally with a TTL so repeated lookups do not
re-spend the free-tier daily budget (1000 checks/day). It is the online,
reputation-focused sibling of `asn-lookup` (which answers AS/country offline).

## Build & test

```bash
make build      # → dist/abuse-lookup  (NEVER `go build` directly)
make test       # go test -race -cover ./...
make check      # lint + test + build-all
make build-all  # cross-compile linux/{amd64,arm64}, darwin/arm64, windows/amd64
make vuln            # govulncheck over the build; `make package` runs it first and stops on a finding
make verify-release  # gate: notarized, fresh, runs at this version, clean linux archives (run before upload)
```

Go 1.27.4+. **No third-party dependencies** — the standard library, plus nlink-jp
modules written on the same rule (`github.com/nlink-jp/mcp` for the MCP
protocol, organization ADR-030, ADR-0001; `github.com/nlink-jp/mcptool` for the
tool conventions, organization ADR-031, ADR-0002).

## Layout

```
main.go                 Entry point; sets main.version, calls app.Run.
internal/abuseipdb/     AbuseIPDB API v2 client: Client interface + HTTPClient.
  client.go             /check + /reports; shared do(); 429→ErrRateLimited, else *APIError.
internal/cache/         TTL JSON cache; atomic write via os.Root; key = IP+max-age+verbose.
internal/config/        Sectioned-TOML subset parser + env/flag resolution.
internal/engine/        Ties config+client+cache: Check (cached), Reports (uncached).
internal/app/           CLI: dispatch, check/reports/doctor/cache/mcp, output.
internal/mcp/           MCP tools on nlink-jp/mcptool (protocol: nlink-jp/mcp, both eras; ADR-0001, ADR-0002)
  codes.go              The tool error codes (the manual's recovery table lists each).
  usage.md              Embedded get_usage manual (pinned by usage_test.go).
```

## Key design decisions

- **Online API, not an offline DB.** Unlike asn-lookup (bulk local DB), every
  live lookup hits the network. The "avoid excessive API calls" goal is met with
  a **local TTL cache** (default 12h) instead of a bulk download.
- **Engine is shared** by CLI and MCP so their behaviour cannot diverge.
- **HTTP client is an interface** (`abuseipdb.Client`) so the engine is tested
  without touching the network; `check`/`reports` share one `do()` helper.
- **Cache freshness lives in the record** (`FetchedAt`), not the file mtime, so
  it survives copies/backups. The cache key is `(IP, max-age, verbose)` — each
  combination is a different response and must not alias. Writes are atomic
  (temp + rename) through `os.Root` so a corrupt/truncated file is never read.
- **Reports are not cached.** `get_reports` / the `reports` command are a
  secondary, paginated detail fetch; pagination is caller-driven (`page`,
  `per_page`).
- **No filesystem, ever.** Every tool result is returned inline; the server owns
  no output directory and takes no `workspace_root`. It used to spill large
  `get_reports` pages to a file, which made the server depend on the client
  having a filesystem it could name — and put the "too big for the model"
  judgement in the one process that cannot know the model's context window.
  Bounding a response is the caller's job (`per_page`) and spilling an oversized
  result is the client's job. Do not reintroduce file mediation here: a page that
  is too large is a `per_page` that was too large.
- **Read-only scope.** The tool never calls AbuseIPDB's write endpoints
  (`report`, `bulk-report`, `clear-address`) — submitting to the shared database
  is out of scope.

## Gotchas

- **The MCP protocol is nlink-jp/mcp's, the tool conventions nlink-jp/mcptool's**
  (ADR-0001, ADR-0002; organization ADR-030, ADR-031). `internal/mcp` never
  handles `initialize` or decodes arguments itself: `New` registers
  `toolsList()` with `mcptool.Add` / `AddNoArgs` (the argument structs' names
  must be the schema's — registration checks it), and `cmdMCP` runs it with
  `serve.Run`. Handlers return values, or `*mcptool.Error` with a code from
  `codes.go`; a new failure gets a code and a row in usage.md's recovery table.
  Tests run on `mcptool/tooltest` (`clienttest_test.go`: `open`, `call`,
  `toolErr`, the probe matrix, the schema contract); compare codes whole —
  `invalid_arguments` contains `invalid_argument`. Before initialize,
  `tools/*` is -32602 — the module's rule, not a defect.

- **API key is a secret:** it is sent via the `Key` header, never placed in a
  URL, and never logged or surfaced in an error. It is deliberately **not** a
  CLI flag (would leak into shell history / the process list) — use
  `ABUSEIPDB_API_KEY` or `[abuseipdb] key`.
- **Rate limit:** free tier is 1000 checks/day. A `429` is a wrapped
  `abuseipdb.ErrRateLimited`; the CLI stops the batch (the quota won't recover
  until the daily reset — no auto-retry). `X-RateLimit-Remaining` drives a
  low-quota warning.
- **Flag order:** `check`/`reports` accept flags interspersed with positional
  IPs via `parseInterspersed` (Go's `flag` otherwise stops at the first
  non-flag). Keep using it if you add positional commands.
- **`mcp` starts without a key:** so `get_usage` / `cache_status` still work;
  API-backed tools fail when no key is configured: `get_reports` as
  `no_api_key`, `check_ip` per address (the entry's `error` holds the
  message). The key travels in the `Key` header only;
  `TestTheKeyNeverReachesAURLOrAnError` pins that no URL or error carries it,
  and the client refuses every redirect, since net/http would forward `Key`
  to the redirect's host (`TestARedirectIsNotFollowedWithTheKey`).
- **Tool schemas are closed and mcptool enforces it.** Every `inputSchema`
  is built by `obj()` in `internal/mcp/tools.go`, which sets
  `additionalProperties: false` (org ADR-021 §10); `mcptool.Add` refuses to
  register an open schema or one whose names are not the argument struct's.
  mcptool decodes every call before the handler runs: an undeclared name
  (in any other case too) or a wrong type is `invalid_arguments` naming it,
  and nothing runs. Omitted or `null` arguments still mean the empty object.
  Do not read raw arguments in a handler.
- **get_usage manual:** `internal/mcp/usage.md` is embedded and returned by the
  `get_usage` tool; the MCP `instructions` (sent when a client opens the
  server: `initialize`, or `server/discover` in the modern era) points clients to it.
  When you add/rename a tool or a result field, update usage.md — `usage_test.go`
  fails if the manual omits a tool name or a documented key term.
- **Attribution:** keep the AbuseIPDB credit in `version`, `--help`, and the
  READMEs. Cached data is local/private and is not redistributed.

## Data source

AbuseIPDB API v2: `https://api.abuseipdb.com/api/v2/check` and `/reports`
(free API key from <https://www.abuseipdb.com/account/api>). Free tier: 1000
checks/day. Key sent via the `Key` header.
