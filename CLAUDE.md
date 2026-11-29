# CLAUDE.md — abuse-lookup

**Organization rules (mandatory): https://github.com/nlink-jp/.github/blob/main/CONVENTIONS.md**

## Purpose

CLI + local MCP server that checks IP reputation against the AbuseIPDB API v2.
Reads IPs, returns the abuse confidence score / report history / usage type /
ISP, and caches results locally with a TTL so repeated lookups do not re-spend
the free-tier daily budget. The online, reputation-focused sibling of
asn-lookup (which answers AS/country offline).

## Build & test

```bash
make build       # Build → dist/abuse-lookup  (never `go build` directly)
make test        # Tests with race detector + coverage
go test ./...    # Same without Makefile
```

## Architecture

```
main.go                 CLI entry: main.version → app.Run
internal/abuseipdb/     AbuseIPDB API v2 client (Client interface + HTTPClient)
internal/cache/         TTL JSON cache; atomic write via os.Root
internal/config/        Sectioned-TOML subset + env/flag resolution
internal/engine/        Check (cached) / Reports (uncached) — shared by CLI & MCP
internal/app/           Dispatch + check/reports/doctor/cache/mcp + output
internal/mcp/           MCP tools on nlink-jp/mcptool (protocol: nlink-jp/mcp, both eras; ADR-0001, ADR-0002)
```

Core logic takes injected dependencies for testability (the HTTP client is an
interface, mocked in tests). **No third-party dependencies** — the standard library, plus nlink-jp
modules written on the same rule (`github.com/nlink-jp/mcp` for the MCP
protocol, organization ADR-030, ADR-0001; `github.com/nlink-jp/mcptool` for the
tool conventions, organization ADR-031, ADR-0002). See [docs/en/architecture.md](docs/en/architecture.md) for the "why".

## Key conventions

- Online API, not an offline DB: every live lookup hits the network; a local TTL
  cache (default 12h) avoids re-spending the daily quota on repeats.
- Engine is shared by CLI and MCP so their behaviour cannot diverge.
- API key is secret: sent via the `Key` header; never in a URL, log, or error;
  never a CLI flag (would leak into shell history / the process list).
- Cache key is `(IP, max-age, verbose)`; freshness lives in the record
  (`FetchedAt`), not the file mtime; writes are atomic (temp + rename, `os.Root`).
- Reports are not cached, and `get_reports` returns the whole page inline: the
  server owns no output directory and takes no `workspace_root`. Bounding a
  response is the caller's job (`per_page`); spilling an oversized one is the
  client's. Do not reintroduce file mediation.
- Read-only scope: never calls AbuseIPDB's write endpoints (`report`,
  `bulk-report`, `clear-address`).
- Attribution: keep the AbuseIPDB credit in `version`, `--help`, and the READMEs;
  cached data is local and not redistributed.

## Communication Language

All communication between contributors and Claude Code is conducted in
**Japanese**.
