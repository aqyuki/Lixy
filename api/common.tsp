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

/** APIがエラーを返すときの本文。 */
@error
model ApiError {
  /** エラーの種類を表す機械向けのコード。 */
  code: string;

  /** 人間向けの説明。表示には使わず、デバッグに使う。 */
  message: string;
}

/** ログインしていない、またはセッションの有効期限が切れている。 */
model UnauthorizedResponse {
  @statusCode statusCode: 401;
  @body body: ApiError;
}
