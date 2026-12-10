import "@typespec/http";
import "./common.tsp";

using Http;

namespace Lixy;

/** ログインしているユーザー。値はIdPが発行したIDトークンのクレームから取る。 */
model User {
  /** IdPでのユーザーの識別子（`sub` クレーム）。 */
  id: string;

  /** 表示名（`name` クレーム）。IdPが返さない場合は省略する。 */
  name?: string;

  /** メールアドレス（`email` クレーム）。IdPが返さない場合は省略する。 */
  email?: string;

  /** アイコン画像のURL（`picture` クレーム）。IdPが返さない場合は省略する。 */
  pictureUrl?: url;
}

/** 現在のセッション。 */
model Session {
  /** ログインしているユーザー。 */
  user: User;
}

/**
 * SPAがfetchで呼ぶ、セッションに関するAPI。
 */
@route("/api/session")
@tag("Session")
@useAuth(SessionCookieAuth)
namespace SessionApi {
  /**
   * 現在のセッションを取得する。
   *
   * SPAは起動時にこのAPIを呼び、401が返ればログイン画面を表示する。
   */
  @get
  @summary("セッションを取得する")
  op get():
    | {
        @statusCode statusCode: 200;
        @body body: Session;
      }
    | UnauthorizedResponse;
}
