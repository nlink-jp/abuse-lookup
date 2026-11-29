# ADR-0002: ツールの作法を nlink-jp/mcptool にする

| 項目 | 値 |
|-------|-----|
| Status | **Accepted**（2026-11-29） |
| Date | 2026-11-29 |
| Binds | abuse-lookup |
| Decision makers | nlink-jp maintainers |
| Triggered by | 組織 ADR-031（MCP のツールの作法を 1 つのモジュールに置き、サーバは写すのをやめる）。issue nlink-jp/abuse-lookup#2 |

## Context

ADR-0001 で、プロトコル層を nlink-jp/mcp に移した。その上の作法は、このリポに写したままだった。
- `internal/mcp/server.go` の殻（`toolResult`・`textResult`・`jsonResult`・ディスパッチ）
- `decodeArgs`・`argNames`
- 起動の差し替え口（`notifyContext`）
- 探り 3 種と管の上のクライアントの試験

abuse-lookup は家系 A の一員で、参照実装は asn-lookup（その ADR-0002）である。

## Decision

mcptool の移行の方針（`docs/ja/migration.ja.md`、v0.1.5 まで）に、asn-lookup と同じく従う。このリポに当てはまる項目は次のとおり。

1. **ツールの登録（方針 §2.1）**:
   - `check_ip` と `get_reports` は、引数の構造体を `mcptool.Add` で登録する。
   - `get_usage`・`cache_status` は `AddNoArgs` で登録する。いまのスキーマは空の `properties: {}` を持つので、そのまま残す。
   - スキーマと構造体の名前の集合は一致していた（登録が確かめる）。
   - **`get_reports` のスキーマの `required` に `ip` を足す。** 説明には「（required）」とあり、ハンドラも無ければ断っていたが、スキーマは必須と宣言していなかった（見つけた不具合）。`tools/list` の `get_reports` に `"required":["ip"]` が加わる。
2. **ハンドラとエラー（方針 §2.2）**: 平文で返していた失敗に、コードを付ける。コードは `internal/mcp/codes.go` に置く。

| 失敗 | コード | details |
|---|---|---|
| `check_ip` に `ip` も `ips` も無い | `missing_argument` | `one_of: ["ip","ips"]` |
| `get_reports` に `ip` が無い・`null` | `missing_argument`（mcptool） | `argument: "ip"` |
| `get_reports` の `ip` が空・IP アドレスでない | `invalid_arguments` | `argument: "ip"` |
| AbuseIPDB の 1 日の上限に達した | `rate_limited` | — |
| API キーが無い | `no_api_key` | — |
| AbuseIPDB が 200 以外を返した（キーが断られた、など） | `api_error` | — |
| 要求が届かない・答えが読めない | `request_failed` | — |
| `cache_status` がキャッシュを読めない | `cache_error` | — |

   - 未知の名前・型の誤りは `invalid_arguments` になる（mcptool）。
   - 文言は、いまの文をそのまま使う（`rate_limited` の「日ごとのリセットを待つ」一文、`invalid IP address "…"` も含む）。ただし `get_reports` に `ip` が無い・`null` の呼び出しは、mcptool が断るので、文言が `provide 'ip' (a single IP address)` から mcptool の `missing required argument "ip"` に変わる（空の `ip` は、いまの文のまま）。
   - `check_ip` は、1 つのアドレスの失敗を、いまと同じくその項目の `error` に入れて残りを答える。上限に達したときだけ、呼び出し全体を `rate_limited` で断る（いまと同じ）。
   - キーを見分けるために、`abuseipdb` に `ErrNoKey` を足す（文言は同じ）。
   - **キーは誤りの文に出ない。** キーは `Key` ヘッダで送り、要求の URL はアドレスと問い合わせだけを持つ。`request_failed` が運ぶ `*url.Error` の URL にもキーは無い（試験で押さえる）。
3. **起動（方針 §2.3）**: `cmdMCP` は `mcp.New(eng, version)` でサーバを作り、`serve.Run` に `serve.Options{Stdin: in, Stdout: out}` を渡して動かす。`notifyContext` は消す。信号の試験は `serve.NotifyContext` の差し替え口で行う。 mcptool の既定の選択肢（`Workers` 1、`QueueDepth` 256、Warn 以上を stderr に出すログ）は、いままでの値と同じである（ADR-0001 の決定 2）。
4. **試験（方針 §5）**:
   - ツールの試験は `tooltest` の上に書き直す。
   - `tooltest.ProbeMatrix` を 1 本と `tooltest.SchemaContract` を 1 本置く（パスを返すツールは無い）。
   - `strict_args_test.go` の所見（綴りの誤りを名前で断る、型の誤りを断る、大文字小文字の違いを断る、断った呼び出しは利用枠を使わない）は、`tooltest` の上で残す。オブジェクトでない引数の試験は消す（nlink-jp/mcp が試験している）。
   - 移行の前後は `mcpsnap` で突き合わせる（前の記録は v0.4.0。キーも設定も無い状態で走らせ、外へは何も出ない）。
5. **依存**: `github.com/nlink-jp/mcptool` v0.1.5 を足す（下限は v0.1.1。ADR-031 §3）。
6. **版**: minor を上げる（v0.5.0）。

## 外から見える変化（mcptool の詳細設計 §5.1 から）

- 値の JSON が 1 行になる（字下げをやめる）。値は同じ。
- `<`・`>`・`&` が逃がされずに届く。報告の `comment` や ISP の名前の `&` が、`\u0026` ではなく `&` で届く。
- 引数の誤りは、平文（`arguments: json: unknown field "…"`）ではなく、`{code, message, details}` の JSON になる。コードは `invalid_arguments`、`details.argument` に名前を入れる。文言は `unknown argument "…"`・`argument "…" must be …` になる。
- 誤りが重なった呼び出しで、最初に返す誤りが変わりうる（未知 → 必須 → 型の順）。
- 結果を書き出せないとき（いまの結果では起きない）は、平文の `encode result: …` ではなく、mcptool の `internal_error` になる。説明書の回復の表に行を足す。
- 平文で返していた失敗は、上の表のコードの JSON になる。
- `get_reports` のスキーマが `ip` を必須と宣言する（上の 1）。`ip` の無い呼び出しの文言は mcptool のものになる（上の 2）。
- 説明書（`usage.md`）の回復の表は、文言ではなくコードで引くように書き直す。

これらの変化は 1 つのコミットにまとめる。どれも殻を mcptool に替えたことから生じ、ほかと切り離しては得られない。

## 見つけた不具合（移行で閉じる）

- エラーにコードが無く、呼び出す側は文言で分けるしかなかった（方針 §2.2 の 5 本の 1 つ）。
- `get_reports` のスキーマが、必須の `ip` を `required` に挙げていなかった。スキーマを読んで呼ぶ相手は、`ip` を省いてよいと読めた。

## Consequences

- `internal/mcp` には、ツール・スキーマ・コードの一覧だけが残る。
- 作法の不具合は mcptool の 1 回の修正で直り、下限を上げれば届く。

## Alternatives considered

| 案 | 採らない理由 |
|---|---|
| いまの殻を残し、中で mcptool を呼ぶ | 写しが残る。ADR-031 §6 の検査（`ToolServer` を mcptool の外で作らない）も通らない |
| 失敗をすべて 1 つのコード（`api_error`）にまとめる | 上限・キーの欠け・ネットワークで、回復の手が違う。説明書の表がコードで引けない |

## References

- 組織 ADR-031、ADR-030、ADR-021 §4
- nlink-jp/mcptool v0.1.5: `docs/ja/migration.ja.md`、`docs/ja/design.ja.md` §5.1
- ADR-0001、asn-lookup の ADR-0002
- issue nlink-jp/abuse-lookup#2
