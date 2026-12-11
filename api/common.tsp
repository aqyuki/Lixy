import "@typespec/http";

using Http;

namespace Lixy;

/**
 * セッションCookieの名前。
 *
 * Cookieの属性は `Secure; HttpOnly; SameSite=Lax; Path=/` とする。
 */
alias SessionCookieName = "__Host-lixy_session";

/** セッションCookieによる認証。 */
model SessionCookieAuth is ApiKeyAuth<ApiKeyLocation.cookie, SessionCookieName>;

/**
 * APIがエラーを返すときの本文。RFC 9457 の Problem Details に従う。
 *
 * 今は `type` を常に `about:blank` にする。そのため、`title` はステータスコードの説明文（`Not Found` など）になる。
 */
@error
model ProblemDetails {
  /** エラーの種類を表すURI。今は常に `about:blank`。 */
  type: url = "about:blank";

  /** エラーの種類の短い説明。人間向けで、画面には表示せずデバッグに使う。 */
  title: string;

  /** 応答のHTTPステータスコードと同じ値。 */
  status: int32;

  /** 今回のエラーに固有の、人間向けの説明。 */
  detail?: string;

  /** 今回のエラーを識別するURI。 */
  instance?: string;
}

/** ログインしていない、またはセッションの有効期限が切れている。 */
model UnauthorizedResponse {
  @statusCode statusCode: 401;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}
