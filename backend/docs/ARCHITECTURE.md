# Backend Architecture

この文書にはbackendの中だけで完結する設計判断を書く。frontendにも影響する設計判断は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) に書く。

## HTTPサーバー

HTTPサーバーにはEcho v5を使う。ルートとエラーハンドラーの設定は `internal/server` の `New` にまとめる。`cmd/server` は、設定の読み込み、ロガーの初期化、サーバーの起動と停止だけを行う。

### 停止

SIGINTかSIGTERMを受け取ったら、新しい接続の受け付けを止め、処理中のリクエストを最大10秒待ってから終了する。

- 待ち時間は固定値にした。設定項目にするのは、変えたい場面が出てからにする。
- 10秒を過ぎても、終了コードは0になる。Echoの `StartConfig.Start` が時間切れでもエラーを返さないためである。

## ヘルスチェック

`GET /_/healthz` は、プロセスが起動してHTTPに応答できることだけを確かめるliveness用のエンドポイントである。応答は常に `200` と `{"status":"ok"}` で、認証は要らない。

DBなどの依存先の状態は確かめない。依存先を含めた判定（readiness）が必要になったら、`/_/readyz` を別に追加する。

## エラーの応答の作り方

エラーの応答の形式は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) の「エラーの応答」に従う。backendでは次のように作る。

- 応答はEchoの標準のハンドラー `echo.ProblemDetailsHTTPErrorHandler(false)` に任せる。`false` にするのは、内部のエラーの文言を `detail` に出さないためである。
- 標準のハンドラーはログを出さない。そのため5xxで応答するときだけ、エラーの詳細をslogに記録してから標準のハンドラーに渡す。ステータスを持たないエラーは500として扱う。
- ハンドラーは `c.JSON` などの応答を書くメソッドの戻り値を、包まずにそのまま返す。このエラーはエラーハンドラーに渡るだけなので、包んでも手がかりが増えない。wrapcheckの指摘は `.golangci.yml` の `extra-ignore-sigs` で除外している。

## アクセスログ

1つのリクエストを処理するたびに、アクセスログをINFOで1件出す。Echoの `middleware.RequestLoggerWithConfig` を `internal/server` の `New` で設定する。属性は `method`、`path`、`status`、`latency`、`remote_ip`、`user_agent` で、エラーの内容は含めない。

Echoの既定の `middleware.RequestLogger()` は使わない。既定のものとは次の2点が異なる。

- 4xxと5xxもINFOで出す。4xxは要求の誤りで、サーバーの異常ではない。5xxは「エラーの応答の作り方」のとおりエラーの詳細を別にERRORで出すため、アクセスログもERRORにすると同じ失敗が2回ERRORで出る。
- クエリを除いたパスだけを出す。OIDCのコールバックではクエリに認可コードが入るため、クエリを出すとログに秘密が残る。
