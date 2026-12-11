# Backend Architecture

この文書にはbackendの中だけで完結する設計判断を書く。frontendにも影響する設計判断は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) に書く。

## HTTPサーバー

HTTPサーバーにはEcho v5を使う。ルートとエラーハンドラーの設定は `internal/server` の `New` にまとめる。`cmd/server` は、設定の読み込み、OpenTelemetryとロガーの初期化、サーバーの起動と停止だけを行う。

### 停止

SIGINTかSIGTERMを受け取ったら、新しい接続の受け付けを止め、処理中のリクエストを最大10秒待ってから終了する。

- 待ち時間は固定値にした。設定項目にするのは、変えたい場面が出てからにする。
- 10秒を過ぎても、終了コードは0になる。Echoの `StartConfig.Start` が時間切れでもエラーを返さないためである。

サーバーを止めたあと、送り切れていないOpenTelemetryのデータを最大5秒かけて送ってから終了する。異常終了のログも送れるよう、ログを出し終えてから送る。

## ヘルスチェック

`GET /_/healthz` は、プロセスが起動してHTTPに応答できることだけを確かめるliveness用のエンドポイントである。応答は常に `200` と `{"status":"ok"}` で、認証は要らない。

DBなどの依存先の状態は確かめない。依存先を含めた判定（readiness）が必要になったら、`/_/readyz` を別に追加する。

## エラーの応答の作り方

エラーの応答の形式は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) の「エラーの応答」に従う。backendでは次のように作る。

- 応答はEchoの標準のハンドラー `echo.ProblemDetailsHTTPErrorHandler(false)` に任せる。`false` にするのは、内部のエラーの文言を `detail` に出さないためである。
- 標準のハンドラーはログを出さない。そのため5xxで応答するときだけ、エラーの詳細をslogに記録してから標準のハンドラーに渡す。ステータスを持たないエラーは500として扱う。
- ハンドラーは `c.JSON` などの応答を書くメソッドの戻り値を、包まずにそのまま返す。このエラーはエラーハンドラーに渡るだけなので、包んでも手がかりが増えない。wrapcheckの指摘は `.golangci.yml` の `extra-ignore-sigs` で除外している。

## OpenTelemetry

トレース、メトリクス、ログをOpenTelemetryで記録し、OTLP/HTTP（protobuf）で送る。設定は `internal/telemetry` の `Setup` にまとめる。

- 送り先は `LIXY_OTEL_ENDPOINT` に、OTLP/HTTPで受け取るサーバーのベースURL（`http://localhost:4318` など）で指定する。シグナルごとに、このURLに `v1/traces`、`v1/metrics`、`v1/logs` を付けて送る。
- `LIXY_OTEL_ENDPOINT` が無いか空のときは何も送らない。それでもスパンは作り、ログに `trace_id` と `span_id` を出す。
- `service.name` は `lixy` に固定した。設定項目にするのは、変えたい場面が出てからにする。
- 伝搬の形式はW3CのTrace ContextとBaggageにした。
- SDKのエラーは標準出力にだけERRORで出し、OpenTelemetryには送らない。SDKの既定ではslogの既定のロガーにINFOで出るため、送れなかったというエラーを送ろうとして、また送れずにエラーが増え続ける。

### `OTEL_*` の環境変数を読まない

設定は、ほかの設定と同じく `LIXY_` で始まる環境変数からだけ読む。SDKは `OTEL_*` の環境変数を多くの場所で読み、オプションでは上書きしきれない。例えば `WithResource` は、渡したリソースに必ず `OTEL_RESOURCE_ATTRIBUTES` などから作ったリソースを混ぜる。新しい版で読む変数が増えることもあるため、`Setup` の最初に `OTEL_` で始まる環境変数をプロセスから消す。

## ログ

ログはslogで出し、`internal/logging` の `Setup` で設定する。同じログを、JSONで標準出力に書き、OpenTelemetryにも送る。最低レベルは `LIXY_LOG_LEVEL` で決め、どちらにも同じレベルを使う。

- 標準出力のログには、`context.Context` にスパンがあれば `trace_id` と `span_id` を、リクエストのIDがあれば `request_id` を足す。ログを出すときは `slog.InfoContext` などでリクエストの `context.Context` を渡す。
- OpenTelemetryに送るログには `request_id` だけを足す。トレースの文脈は、OpenTelemetryのログのレコードが自分で持つためである。

## アクセスログ

1つのリクエストを処理するたびに、アクセスログをINFOで1件出す。Echoの `middleware.RequestLoggerWithConfig` を `internal/server` の `New` で設定する。属性は `method`、`path`、`status`、`latency_ms`、`remote_ip`、`user_agent` と、「ログ」のとおり足す `trace_id`、`span_id`、`request_id` で、エラーの内容は含めない。`latency_ms` は処理時間をミリ秒の数値（小数を含む）で出す。単位をキーに入れて読み違えを防ぎ、文字列にせず数値として集計できるようにした。

Echoの既定の `middleware.RequestLogger()` は使わない。既定のものとは次の2点が異なる。

- 4xxと5xxもINFOで出す。4xxは要求の誤りで、サーバーの異常ではない。5xxは「エラーの応答の作り方」のとおりエラーの詳細を別にERRORで出すため、アクセスログもERRORにすると同じ失敗が2回ERRORで出る。
- クエリを除いたパスだけを出す。OIDCのコールバックではクエリに認可コードが入るため、クエリを出すとログに秘密が残る。

## ミドルウェア

ミドルウェアは `internal/server` の `New` で設定する。

`Pre` には `middleware.RemoveTrailingSlash` を登録する。ルーティングより前にパスの末尾のスラッシュを除くため、`/_/healthz/` には `/_/healthz` と同じハンドラーが応答する。リダイレクトはしない。

`Use` には次の順に登録する。先に登録したものほど外側で動く。

1. `github.com/labstack/echo-otel/v5` のミドルウェアは、リクエストごとにスパンを作り、HTTPのメトリクスを記録する。最も外側に置き、内側のミドルウェア、ハンドラー、エラーハンドラーが出すログに、このスパンの `trace_id` と `span_id` が付くようにする。`Use` のミドルウェアはルーティングのあとに動くため、スパンの名前と `http.route` にはルートが入る。OpenTelemetryの `otelecho` はEcho v4向けで非推奨になったため使わない。
2. `RequestID` は、リクエストのIDを決めて `X-Request-Id` ヘッダーで返す。リクエストにIDがあれば、それをそのまま使う。IDはリクエストの `context.Context` にも入れ、ログの `request_id` に出す。OpenTelemetryのミドルウェアのすぐ内側に置き、内側のミドルウェア、ハンドラー、エラーハンドラーがどれも同じIDを読めるようにする。
3. `RequestLoggerWithConfig` は、アクセスログを出す。設定は「アクセスログ」のとおり。
4. `Recover` は、ハンドラーのパニックをエラーに変える。アクセスログより内側に置くため、パニックはエラーハンドラーで500のProblem Detailsになり、アクセスログとエラーのログにも残る。
5. `Secure` は、`X-Content-Type-Options: nosniff` と `X-Frame-Options: SAMEORIGIN` を付ける。Echoの既定の設定が付ける `X-XSS-Protection: 1; mode=block` は外した。今のブラウザはこのヘッダーを無視し、使っていた古いブラウザではXSSフィルター自体が悪用されうるためである。CSRFより外側に置き、CSRFで拒否した応答にもヘッダーを付ける。
6. `CSRFWithConfig` は、CSRFを防ぐ。

### CSRF

Echoの `CSRFWithConfig` は、まず `Sec-Fetch-Site` ヘッダーで判定する。POSTなどの状態を変えるメソッドでは、`same-origin` と `none` を通し、`same-site` と `cross-site` を403で拒否する。`Sec-Fetch-Site` を送らないブラウザでは、`_csrf` Cookieのトークンと `X-CSRF-Token` ヘッダーのトークンを比べる。トークンがなければ400を返す。

既定の設定から次の点を変えた。

- ルーティングで404か405になったリクエストは検査しない。Echoは `Use` のミドルウェアをルーティングのあとに動かすため、検査すると `POST /_/healthz` が405ではなく400になる。どのハンドラーにも届かないリクエストは状態を変えないので、ルーティングのエラーをそのまま返す。
- Cookieに `Path=/` を付ける。既定ではPathを付けないため、ブラウザは最初にCookieを受け取ったパスのディレクトリにだけCookieを送る。それでは、SPAがほかのパスに送るリクエストでトークンの検査に失敗する。
- Cookieに `Secure` と `SameSite=Strict` を付ける。認証のCookie（`api/auth.tsp` の `__Host-lixy_auth` など）と同じく、HTTPSでだけ送る。フロントエンドとAPIは同じオリジンから配信するので（[`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) の「配信の構成」）、別サイトからのリクエストにCookieを送らない `Strict` でも困らない。

`HttpOnly` は既定のまま付けない。SPAがCookieのトークンを読み、`X-CSRF-Token` ヘッダーに入れるためである。
