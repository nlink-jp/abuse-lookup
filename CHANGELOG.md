# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [0.5.1] - 2026-12-31

### Fixed

- Release archives no longer contain the absolute paths of the machine that built
  them (`go build -trimpath`), and `make verify-release` refuses an
  archive that does.
- Linux archives record `root:root` as the owner of every file. They named the
  account that built them.
- Built with Go 1.27.5, which `go.mod` now requires (it was 1.27.4). The
  published binaries were built with Go 1.27.4, whose standard library has
  GO-2026-7038, GO-2026-7049, GO-2026-7051 and GO-2026-7052.

## [0.5.0] - 2026-11-29

### Changed

- **The MCP tools run on the organization's tool-conventions module,
  nlink-jp/mcptool** (ADR-0002, organization ADR-031): arguments are decoded
  before a tool runs, errors are structured, and the server is run by
  mcptool's `serve.Run`. What a client sees:
  - **Errors are JSON with a code**: `{"code": …, "message": …, "details": …}`
    in place of plain text. An unknown or wrong-typed argument is
    `invalid_arguments` with the argument in `details.argument` (worded
    `unknown argument "…"` / `argument "…" must be …`); `check_ip` with
    neither `ip` nor `ips` is `missing_argument` with `details.one_of`; a
    failed lookup is `rate_limited`, `no_api_key`, `api_error` or
    `request_failed`, and an unreadable cache `cache_error`, with today's
    messages. The `get_usage` manual's recovery table is read by code.
  - **`get_reports` declares `ip` required** in its schema; left out or
    `null` it is `missing_argument` naming `ip` (worded `missing required
    argument "ip"`, where it was `provide 'ip' (a single IP address)`), and an
    empty one or one that is not an IP address is `invalid_arguments` naming
    it, with today's message.
  - Results are JSON on one line (no indentation), and `<`, `>` and `&` arrive
    unescaped (an `&` in a report's comment no longer arrives as `\u0026`).
    The values are the same.
  - With several problems in one call, the first one reported may change
    (unknown → missing → type).
  - A result that cannot be encoded (none of today's can fail to) is
    `internal_error`; it used to be the plain text `encode result: …`.

### Fixed

- `get_reports`' schema did not list its required `ip` under `required`.

### Security

- **A redirect is no longer followed with the API key.** net/http forwards a
  custom header such as `Key` to whatever host a redirect names, so an API
  host or a configured `base_url` answering with a redirect would have sent
  the key there — over plain HTTP if the redirect said so. The client now
  refuses every redirect; the lookup fails as `request_failed` (the CLI's
  `check` and `reports` fail the same way).

## [0.4.0] - 2026-11-28

### Added

- **The MCP server speaks both eras of the protocol** (ADR-0001): the
  2026-07-28 revision, whose clients probe with `server/discover`, as well as
  the earlier `initialize` handshake (2025-11-25, 2025-06-18, 2024-11-05). The
  protocol layer is now the organization's shared module nlink-jp/mcp
  (organization ADR-030); the tools, their arguments and their results are
  unchanged.

### Changed

- Protocol details now follow the module:
  - `tools/list`, `tools/call` and unknown methods before `initialize` are
    refused with -32602 (an unknown method was -32601);
  - `arguments` that is not an object is refused with -32602 before reaching
    the tool;
  - a request with `"id":null`, or without `"jsonrpc":"2.0"`, gets -32600;
  - messages are read one per line (up to 16 MiB) instead of as a JSON stream;
  - a parse error or a batch no longer ends the server (a batch gets -32600);
  - a panic in a tool is answered -32603 and the server goes on (it crashed);
  - up to 256 calls wait behind a running one; more are refused with -32603
    "server busy";
  - `notifications/cancelled` now cancels the call.
    A cancelled check stops its HTTP request; the cache is written whole to a
    temporary file and renamed (os.Root), outside any cancellation path, so no
    entry is ever partial; a temp file left by a process ended part-way (a
    SIGTERM past the shutdown grace) is removed by `abuse-lookup cache --clear`.

  Requests piped in are still all answered before the server exits at end of
  input.

### Fixed

- An argument spelt in another case (`{"IP": ...}`) was accepted as the declared one; it is now refused by name.
- SIGINT or SIGTERM ended the MCP server by killing the process; a signal now ends it through its context, so its cleanup runs.
- `abuse-lookup cache --clear` left behind the temp file a write leaves when the process ends part-way (a SIGTERM past the shutdown grace, a crash); it now removes it too.

## [0.3.2] - 2026-11-27

### Changed

- `make vuln` — and so `make package` — scans every platform in `PLATFORMS`,
  with the environment `build-all` builds each with. It scanned the host's
  build alone, so an advisory in a Linux- or Windows-only package could not
  stop a release.

### Fixed

- **`initialize` no longer echoes back whichever protocol version the client
  asks for.** The server answers with the requested revision only when it
  satisfies it (2025-11-25, 2025-06-18 or 2024-11-05), and with 2025-11-25
  otherwise, as the MCP lifecycle requires. A client asking for 2026-07-28 was
  told the server spoke it, while the server went on speaking the
  handshake-based protocol. 2025-03-26 is not offered: it requires accepting
  JSON-RPC batches, which this server does not.

## [0.3.1] - 2026-11-14

### Security

- **Rebuilt with Go 1.27.4, which `go.mod` now requires** (it was `go 1.25.0`).
  No code of the tool changed. v0.3.0 was built with Go 1.27.1; `govulncheck
  -mode binary` finds 10 standard-library advisories in its darwin-arm64
  binary, in `crypto/tls`, `crypto/x509`, `net/http` and `net/textproto`:
  GO-2026-6603, GO-2026-6605, GO-2026-6607, GO-2026-6608, GO-2026-6610,
  GO-2026-6611, GO-2026-6613, GO-2026-6617, GO-2026-6809, GO-2026-6859. All are
  fixed by Go 1.27.4. Binary mode shows that an affected function is linked
  into the binary, not that the tool calls it; each advisory is described at
  `https://pkg.go.dev/vuln/<ID>`.

### Changed

- `make package` runs `govulncheck ./...` first (`make vuln`) and stops on a
  finding, so a release cannot be built past one.

### Fixed

- **`make verify-release` now fails closed.** Its last block chained unzip, the
  packaged binary's `--version` and `spctl` with `&&` and ended the whole chain
  in `|| true`, so a zip that did not unpack or a binary that did not run exited
  0 and the upload proceeded. Each step is now judged on its own, the packaged
  binary's `--version` must contain the tag being released, and only the
  informational `spctl` line may be ignored. Matches the org template
  (CONVENTIONS.md §Code Signing → Verifying a release).
- **The Linux archives no longer carry macOS file metadata.** macOS `tar` wrote
  each bundled file's extended attributes (`com.apple.provenance`, and a Dropbox
  attribute where the tree is synced) into the `.tar.gz` twice: as AppleDouble
  `._` members, which GNU tar extracts as stray `._<name>` files beside the real
  ones, and as `LIBARCHIVE.xattr.*` / `SCHILY.xattr.*` pax headers, which it
  reports as unknown keywords. `make package` now archives with
  `COPYFILE_DISABLE=1 tar --no-xattrs`; each setting stops one of the two.
  Archives already published still carry them; the files themselves are
  unaffected.

### Internal

- `make verify-release` also judges each Linux archive: no AppleDouble or other
  macOS metadata members — listed with `--options 'tar:!mac-ext'`, because a
  plain macOS listing folds `._` members away — no extended attributes as pax
  headers, and exactly the canonical binary, `README.md` and `LICENSE`, compared
  in the C locale.
- The Linux-archive check in `make verify-release` reads each archive's pax
  headers with Python's `tarfile` instead of grepping the decompressed stream,
  which also matched file text that names the keywords (a bundled CHANGELOG,
  for one).

## [0.3.0] - 2026-09-21

### Changed

- **An MCP tool call carrying an argument the tool does not declare now fails
  instead of being quietly ignored.** This is a deliberate behaviour change,
  required by org ADR-021 §4. Until now a misspelt argument was dropped and the
  call ran without it: `refresh_` instead of `refresh` returned a cached
  answer that read as a freshly fetched one, and a misspelt `per_page` returned
  a page of whatever size the server chose. Every tool — including
  `get_usage` and `cache_status`, which take no arguments — now decodes with
  `DisallowUnknownFields` and refuses the call, naming the offending field:
  `arguments: json: unknown field "refresh_"`.

  A malformed argument object is refused for the same reason. The decode error
  used to be discarded along with the unknown field, so `{"ip": 123}` ran as if
  no address had been supplied and came back with "provide 'ip'" — an answer
  that contradicted the request. It now reports the type mismatch.

  Nothing runs before the arguments decode, so a rejected call spends no
  AbuseIPDB quota. Omitting `arguments`, or sending `{}` or `null`, still means
  "no arguments" and is not an error. There is no compatibility shim: an
  argument name this server does not declare has never meant anything, so the
  only fix is to correct it.

### Fixed

- **Every MCP tool input schema is closed.** The schemas omitted
  `additionalProperties: false`, so a mistyped argument read as a legitimate one
  to any client that validates against them. Schemas are now built through a
  single `obj()` helper that sets the flag, and an arch test fails if a tool's
  schema omits it — org ADR-021 §10 requires the test as well as the flag,
  because a rule stated only in prose is re-decided by whoever adds the next
  tool.

## [0.2.1] - 2026-09-21

### Fixed

- A number in the config file was accepted when it was not one. `NaN` passed the
  range check — it fails every comparison, so "reject what is below the floor"
  lets it through — and `Inf` or `1e300` overflowed the duration it became.
  Ranges are now stated from the inside, with a ceiling.

## [0.2.0] - 2026-08-31

### Changed

- **`get_reports` always returns the page inline.** The MCP tool no longer
  writes large pages to a file, and `workspace_root` / `workspace_id` / `limit`
  are gone from its schema along with the `reports_file` / `truncated` /
  `preview` / `note` result fields. The size of one response is bounded by
  `per_page`, and `page` walks the rest — `total` and `count` are unchanged, so
  nothing is dropped.

  Migration: replace a `workspace_root` call plus a file read with a smaller
  `per_page` and, when `has_next_page` is true, a request for `page+1`.

### Removed

- The `[mcp] workspace` config key and the `ABUSE_LOOKUP_WORKSPACE` environment
  variable. The server no longer has an output directory: it touches no
  filesystem, so it works unchanged against a client that has none.

## [0.1.0] - 2026-07-14

### Added

- Initial implementation.
- `check` — IP → AbuseIPDB reputation (abuse confidence score, country, usage
  type, ISP, domain, report counts, last-reported date, whitelist/Tor flags);
  multiple addresses and stdin input; `--max-age`, `--verbose`, `--refresh`;
  human block and JSON Lines output.
- `reports` — IP → paginated individual abuse reports (`--page`, `--per-page`,
  `--max-age`); human and JSON Lines output.
- `doctor` — report API-key configuration and cache health without spending
  quota.
- `cache` — show cache status; `--clear` to discard.
- `mcp` — local stdio MCP server exposing `get_usage`, `check_ip`,
  `get_reports`, and `cache_status`. `get_usage` returns an embedded operating
  manual (tools, caching model, workspace model, recovery table), and the server
  advertises it via the initialize `instructions` field.
- Local TTL cache keyed by `(IP, max-age, verbose)`: fresh results are served
  without spending API quota; per-IP JSON written atomically (temp + rename,
  `os.Root` containment) so a corrupt cache is never read. Configurable via
  `[cache] ttl_hours` (default 12h) and `--refresh`.
- File-mediated large `get_reports` pages: page metadata + a preview are returned
  inline, and the full page is written to a file in an agent-prepared
  `workspace_root` (with `os.Root` symlink containment) so a busy IP cannot flood
  the caller's context.
- Rate-limit handling: `X-RateLimit-Remaining` surfaced with a low-quota warning;
  `429` returned as a clear error with no automatic retry.
- Configuration via sectioned TOML (`~/.config/abuse-lookup/config.toml`) and
  `ABUSEIPDB_API_KEY` / `ABUSE_LOOKUP_KEY` environment variables; the API key is
  sent via the `Key` header and never appears in a URL, log, or error.
- Zero external dependencies (standard library only).
- AbuseIPDB attribution in `version`, `--help`, and the README.
