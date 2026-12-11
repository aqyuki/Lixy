import "@typespec/http";
import "./common.tsp";
import "./auth.tsp";
import "./session.tsp";
import "./health.tsp";

using Http;

@service(#{ title: "Lixy API" })
namespace Lixy;
