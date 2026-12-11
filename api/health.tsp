import "@typespec/http";

using Http;

namespace Lixy;

/** サーバーの状態。 */
model HealthStatus {
  /** サーバーが応答できるときは常に `ok`。 */
  status: "ok";
}

/**
 * 運用向けのAPI。
 *
 * `/_/*` は運用向けに予約したパスで、SPAからは呼ばない。
 */
@route("/_/healthz")
@tag("Health")
namespace Health {
  /**
   * サーバーが応答できることを確かめる。
   *
   * 運用での死活監視（liveness）に使う。DBなどの依存先の状態は確かめない。
   * 認証は要らない。
   */
  @get
  @summary("サーバーの状態を取得する")
  op get(): {
    @statusCode statusCode: 200;
    @body body: HealthStatus;
  };
}
