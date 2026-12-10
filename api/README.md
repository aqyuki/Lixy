# api

このディレクトリでは、フロントエンドとバックエンドの通信に利用するAPIのスキーマ定義を管理している。
APIスキーマは[TypeSpec](https://typespec.io/)で記述され、その後OpenAPI 3.1 に変換される。

## 生成ファイルの扱い

本プロジェクトではTypeSpecのファイルからOpenAPIを生成するが、生成したファイルもGitの管理対象としている。

## mise tasks

```bash
# OpenAPIの生成
mise run //api:build

# フォーマットの検査
mise run //api:check:format

# ファイルの整形
mise run //api:fix:format
```
