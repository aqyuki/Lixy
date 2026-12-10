import "@typespec/http";
import "./common.tsp";

using Http;

namespace Lixy;

/**
 * ログイン処理の途中の情報を持つCookieの名前。
 *
 * `/auth/login` で発行し、`/auth/callback` で検証したあとに消す。
 * 中身は state・nonce・PKCEのcode_verifier・ログイン後に戻るパスで、改ざんを防ぐために暗号化する。
 * Cookieの属性は `Secure; HttpOnly; SameSite=Lax; Path=/; Max-Age=600` とする（`__Host-` 接頭辞のため `Path=/` に固定される）。
 * SameSite=Lax にするのは、IdPからのリダイレクト（別サイトからのトップレベルのGET）でもCookieを送らせるため。
 */
alias LoginTransactionCookieName = "__Host-lixy_auth";

/**
 * ログインに失敗したときに、`/login` へのリダイレクトで `error` クエリに付けるコード。
 */
enum LoginErrorCode {
  /** IdPでユーザーがログインを取り消した、またはIdPが拒否した。 */
  accessDenied: "access_denied",

  /** IdPでは認証できたが、Lixyの利用を許可したユーザーではない。 */
  userNotAllowed: "user_not_allowed",

  /** ログイン処理を照合できなかった。Cookieの期限切れ、stateの不一致、パラメータの不足など。 */
  invalidRequest: "invalid_request",

  /** IdPとの通信やIDトークンの検証に失敗した。 */
  idpError: "idp_error",
}

/**
 * ブラウザの画面遷移で呼ぶ、OIDCでのログインとログアウトのエンドポイント。
 *
 * GoサーバーがOIDCのRelying Partyになり、Authorization Code Flow と PKCE（S256）を使う。
 * トークンはサーバーだけが持ち、ブラウザにはセッションCookieだけを渡す。
 */
@route("/auth")
@tag("Auth")
namespace Auth {
  /**
   * ログインを始める。
   *
   * state・nonce・PKCEのcode_verifierを作ってCookieに保存し、IdPの認可エンドポイントへリダイレクトする。
   * 認可リクエストには `response_type=code`、`scope=openid profile email`、`code_challenge_method=S256` を付ける。
   *
   * すでにログインしていても、新しくログインをやり直す。
   */
  @get
  @route("/login")
  @summary("ログインを始める")
  op login(
    /**
     * ログイン後に戻るSPAのパス。`/` で始まる同一オリジンのパスだけを受け付ける。
     * `//` や `/\` で始まる値、絶対URLなど条件を満たさない値は無視して `/` に戻す。
     * 省略した場合も `/` に戻す。
     */
    @query return_to?: string,
  ): {
    @statusCode statusCode: 302;

    /** IdPの認可エンドポイントのURL。 */
    @header("Location") location: url;

    /** ログイン処理の途中の情報を持つCookie（`__Host-lixy_auth`）を発行する。 */
    @header("Set-Cookie") setCookie: string;
  };

  /**
   * IdPからのリダイレクトを受け取り、ログインを完了する。
   *
   * IdPのRedirect URIとして登録する。サーバーは次の順に処理する。
   *
   * 1. Cookieのstateとクエリの `state` が一致することを確かめる。
   * 2. `iss` があれば、設定したIssuerと一致することを確かめる（RFC 9207）。
   * 3. `code` とcode_verifierをトークンエンドポイントに送り、IDトークンを受け取る。
   * 4. IDトークンの署名・`iss`・`aud`・`exp`・`nonce` を検証する。
   * 5. `sub` が利用を許可したユーザーであることを確かめる。
   * 6. セッションを作ってセッションCookieを発行し、`return_to` で指定されたパスへリダイレクトする。
   *
   * 失敗した場合はセッションを作らず、`/login?error={LoginErrorCode}` へリダイレクトする。
   * どちらの場合もログイン処理の途中の情報を持つCookieは消す。
   *
   * クエリパラメータはIdPが付けるもので、成功時は `code` と `state`、失敗時は `error` と `state` が届く。
   * 不足していても400にはせず、`invalid_request` として `/login` へリダイレクトする。
   */
  @get
  @route("/callback")
  @summary("ログインを完了する")
  op callback(
    /** 認可コード。 */
    @query code?: string,

    /** 認可リクエストに付けたstate。 */
    @query state?: string,

    /** 認可レスポンスを発行したIssuer（RFC 9207）。 */
    @query iss?: string,

    /** IdPが返したエラーコード（`access_denied` など）。 */
    @query error?: string,

    /** IdPが返したエラーの説明。ログに残すだけで画面には出さない。 */
    @query error_description?: string,

    /** ログイン処理の途中の情報を持つCookie。 */
    @cookie(LoginTransactionCookieName) loginTransaction?: string,
  ): {
    @statusCode statusCode: 302;

    /**
     * 成功時は `return_to` で指定されたSPAのパス。
     * 失敗時は `/login?error={LoginErrorCode}`。
     */
    @header("Location") location: string;

    /**
     * 成功時はセッションCookie（`__Host-lixy_session`）を発行する。
     * 成功・失敗のどちらでも、ログイン処理の途中の情報を持つCookie（`__Host-lixy_auth`）を消す。
     */
    @header("Set-Cookie") setCookie: string;
  };

  /**
   * ログアウトする。
   *
   * サーバーのセッションを消し、セッションCookieを消して `/` へリダイレクトする。
   * IdPのセッションは終了させない。
   * ログインしていない状態で呼んでも同じ応答を返す。
   *
   * CSRFは、セッションCookieを `SameSite=Lax` にして別サイトからのPOSTでは送られないようにして防ぐ。
   */
  @post
  @route("/logout")
  @summary("ログアウトする")
  op logout(
    /** セッションCookie。 */
    @cookie(SessionCookieName) session?: string,
  ): {
    @statusCode statusCode: 303;

    /** 常に `/`。 */
    @header("Location") location: string;

    /** セッションCookie（`__Host-lixy_session`）を消す。 */
    @header("Set-Cookie") setCookie: string;
  };
}
