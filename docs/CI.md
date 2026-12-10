# CI

本プロジェクトのCIにはGitHub Actionsを利用しており、以下のフローで実行される。

```mermaid
flowchart
  secret["Secret Scan"]
  oxfmt["oxfmt"]
  gomod["go mod tidy -diff"]
  golangci["golangci-lint"]
  declscope["declscope"]
  go-test["go test ./..."]
  report-go-test["Test report"]
  go-generate["go generate ./..."]
  tsp-format["tsp format"]
  tsp-build["tsp build"]
  oxlint["oxlint"]
  web-test["web test"]
  web-build["react-router build"]

  secret --> gomod
  secret --> oxfmt
  secret --> tsp-format
  secret --> tsp-build
  gomod --> golangci
  gomod --> declscope
  gomod --> go-test
  go-test --> report-go-test
  gomod --> go-generate
  secret --> oxlint
  secret --> web-test
  secret --> web-build
```

Secret Scan と oxfmt 以外のジョブは、backend・api・frontend のうち関係するファイルが変わったときだけ実行する。どのファイルの変更でどのジョブが走るかは `.github/workflows/ci.yml` の `changes` ジョブで決めている。

PR で保存したキャッシュは、PR がマージされたり閉じられたりしたときに `.github/workflows/cleanup-pr-cache.yml` で削除する。
