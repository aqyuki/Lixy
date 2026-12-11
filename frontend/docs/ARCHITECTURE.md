# Frontend Architecture

この文書にはfrontendの中だけで完結する設計判断を書く。backendにも影響する設計判断は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) に書く。

## データの取得と更新

React RouterはSPAモード（`ssr: false`）でビルドする。そのため、サーバーで動く `loader` と `action` は使えない。データの取得と更新は、`clientLoader` と `clientAction` から `/api/*` のAPIをfetchで呼んで行う。

SPAモードにした理由は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) の「配信の構成」を参照すること。

## ルートのパス

`/api/*`、`/auth/*`、`/_/*` はサーバーが予約しているので、SPAのルートには使わない。予約の内容は [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) の「パスの名前空間」を参照すること。

## ログインとログアウト

ログインとログアウトはfetchではなくブラウザの画面遷移で `/auth/*` を呼ぶ。ログインは `/auth/login` へのリンクで、ログアウトは `/auth/logout` へのPOSTのフォーム送信で行う。ログインの失敗は `/login` へのリダイレクトの `error` クエリで受け取る。
