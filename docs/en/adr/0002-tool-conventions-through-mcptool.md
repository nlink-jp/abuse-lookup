# ADR-0002: The tool conventions come from nlink-jp/mcptool

| Field | Value |
|-------|-------|
| Status | **Accepted** (2026-11-29) |
| Date | 2026-11-29 |
| Binds | abuse-lookup |
| Decision makers | nlink-jp maintainers |
| Triggered by | Organization ADR-031 (the MCP tool conventions live in one module, and the servers stop copying them). Issue nlink-jp/abuse-lookup#2 |

## Context

ADR-0001 moved the protocol layer onto nlink-jp/mcp. The conventions above it stayed copied into this repository:
- the shell in `internal/mcp/server.go` (`toolResult`, `textResult`, `jsonResult`, the dispatch);
- `decodeArgs` and `argNames`;
- the serving hook (`notifyContext`);
- the tests of the three probe clients and of a client over a pipe.

abuse-lookup is in family A; its reference is asn-lookup (its ADR-0002).

## Decision

Follow mcptool's migration policy (`docs/en/migration.md`, up to v0.1.5), as asn-lookup did. What applies here:

1. **Registering the tools (policy §2.1)**:
   - `check_ip` and `get_reports` are registered with `mcptool.Add` over a struct of their arguments.
   - `get_usage` and `cache_status` are registered with `AddNoArgs`. Their schemas carry an empty `properties: {}`, kept as they are.
   - The schema and the struct name the same set (registration checks it).
   - **`ip` joins `get_reports`' schema `required`.** Its description said "(required)" and the handler refused a call without it, but the schema never declared it (a defect found). `get_reports` in `tools/list` gains `"required":["ip"]`.
2. **Handlers and errors (policy §2.2)**: the failures answered in plain text get codes, kept in `internal/mcp/codes.go`.

| Failure | Code | details |
|---|---|---|
| `check_ip` with neither `ip` nor `ips` | `missing_argument` | `one_of: ["ip","ips"]` |
| `get_reports` with `ip` left out or `null` | `missing_argument` (mcptool) | `argument: "ip"` |
| `get_reports` with `ip` empty or not an IP address | `invalid_arguments` | `argument: "ip"` |
| AbuseIPDB's daily limit reached | `rate_limited` | — |
| No API key | `no_api_key` | — |
| AbuseIPDB answered other than 200 (a refused key, say) | `api_error` | — |
| The request did not complete, or its answer did not decode | `request_failed` | — |
| `cache_status` cannot read the cache | `cache_error` | — |

   - An unknown name or a wrong type is `invalid_arguments` (mcptool).
   - The messages are today's, word for word (including `rate_limited`'s "wait for the daily reset" and `invalid IP address "…"`) — except that `get_reports` with `ip` left out or `null` is refused by mcptool, so its message changes from `provide 'ip' (a single IP address)` to mcptool's `missing required argument "ip"` (an empty `ip` keeps today's).
   - `check_ip` keeps one address's failure in that entry's `error` and answers the rest, as today. Only the rate limit refuses the whole call, as `rate_limited` (as today).
   - `abuseipdb` gains `ErrNoKey` so the missing key can be told apart (same wording).
   - **The key never appears in an error.** It travels in the `Key` header; the request URL holds the address and the query only, so the URL inside the `*url.Error` that `request_failed` carries holds no key either (a test pins it).
3. **Serving (policy §2.3)**: `cmdMCP` builds the server with `mcp.New(eng, version)` and runs it with `serve.Run`, passing `serve.Options{Stdin: in, Stdout: out}`. `notifyContext` goes; the signal test uses the `serve.NotifyContext` hook. mcptool's default options (`Workers` 1, `QueueDepth` 256, a logger of Warn and above to stderr) are today's values (ADR-0001's decision 2).
4. **Tests (policy §5)**:
   - The tool tests are rewritten on `tooltest`.
   - One `tooltest.ProbeMatrix` and one `tooltest.SchemaContract` (no tool returns a path).
   - What `strict_args_test.go` holds — a misspelling refused by name, a wrong type refused, another case refused, a refused call spending no quota — stays, on `tooltest`. The test of arguments that are not an object goes (nlink-jp/mcp tests it).
   - Before and after are compared with `mcpsnap` (the before is v0.4.0; run with no key and no configuration, so nothing goes out).
5. **Dependency**: add `github.com/nlink-jp/mcptool` v0.1.5 (the floor is v0.1.1; ADR-031 §3).
6. **Version**: a minor bump (v0.5.0).

## What a client sees change (from mcptool's detailed design §5.1)

- The value's JSON is one line (no more indentation). The values are the same.
- `<`, `>` and `&` arrive unescaped: an `&` in a report's `comment` or an ISP's name arrives as `&`, not `\u0026`.
- An argument error is `{code, message, details}` JSON instead of plain text (`arguments: json: unknown field "…"`): the code is `invalid_arguments`, with the name in `details.argument`, worded `unknown argument "…"` / `argument "…" must be …`.
- With several problems in one call, the first one reported may change (unknown → missing → type).
- A result that cannot be encoded (none of today's results can fail to) is mcptool's `internal_error`, not the plain-text `encode result: …`; the manual's recovery table gains its row.
- The failures answered in plain text become the coded JSON of the table above.
- `get_reports`' schema declares `ip` required (1 above); a call without `ip` gets mcptool's wording (2 above).
- The manual's (`usage.md`) recovery table is rewritten to be read by code, not by wording.

These changes share one commit: each follows from swapping the shell for mcptool, and none can be had without the others.

## Defects found (closed by the migration)

- Errors had no code, so a caller could tell them apart only by their wording (one of policy §2.2's five).
- `get_reports`' schema did not list its required `ip` under `required`, so a client reading the schema could take `ip` as optional.

## Consequences

- `internal/mcp` keeps only the tools, their schemas and the list of codes.
- A defect in a convention is fixed once in mcptool and reaches this server by a floor raise.

## Alternatives considered

| Option | Why not |
|---|---|
| Keep the shell and call mcptool inside it | The copy stays, and ADR-031 §6's check (no `ToolServer` built outside mcptool) fails |
| One code (`api_error`) for every failure | The limit, a missing key and the network each call for a different recovery, and the manual's table could not be read by code |

## References

- Organization ADR-031, ADR-030, ADR-021 §4
- nlink-jp/mcptool v0.1.5: `docs/en/migration.md`, `docs/en/design.md` §5.1
- ADR-0001, asn-lookup's ADR-0002
- Issue nlink-jp/abuse-lookup#2
