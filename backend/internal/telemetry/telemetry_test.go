package telemetry

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"

	"github.com/aqyuki/Lixy/backend/internal/config"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

// Setup は OpenTelemetry の既定のプロバイダーと環境変数を書き換えるため、どのテストも並行に動かさない。

func TestSetupIgnoresOTelEnv(t *testing.T) {
	// SDK がこの値を読むと、スパンを記録しなくなる。
	t.Setenv("OTEL_TRACES_SAMPLER", "always_off")

	shutdown, err := Setup(t.Context(), config.OTelConfig{Endpoint: nil})
	if err != nil {
		t.Fatalf("予期しないエラー: %v", err)
	}

	t.Cleanup(func() {
		if err := shutdown(context.Background()); err != nil {
			t.Errorf("止められない: %v", err)
		}
	})

	if v, ok := os.LookupEnv("OTEL_TRACES_SAMPLER"); ok {
		t.Errorf("OTEL_TRACES_SAMPLER が残っている: %q", v)
	}

	// 送り先が無くても、ログに trace_id と span_id を出せるスパンを作る。
	_, span := otel.Tracer("test").Start(t.Context(), "test")
	defer span.End()

	if sc := span.SpanContext(); !sc.IsValid() || !sc.IsSampled() {
		t.Errorf("記録するスパンを作れない: %+v", sc)
	}
}

func TestSetupSendsToEndpoint(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.name=other,deployment.environment.name=test")

	var (
		mu     sync.Mutex
		bodies = map[string][]byte{}
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("本文を読めない: %v", err)
		}

		mu.Lock()
		bodies[r.URL.Path] = body
		mu.Unlock()

		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(srv.Close)

	endpoint, err := url.Parse(srv.URL + "/otlp")
	if err != nil {
		t.Fatalf("URL を読めない: %v", err)
	}

	shutdown, err := Setup(t.Context(), config.OTelConfig{Endpoint: endpoint})
	if err != nil {
		t.Fatalf("予期しないエラー: %v", err)
	}

	_, span := otel.Tracer("test").Start(t.Context(), "test")
	span.End()

	counter, err := otel.Meter("test").Int64Counter("test")
	if err != nil {
		t.Fatalf("カウンターを作れない: %v", err)
	}

	counter.Add(t.Context(), 1)

	var record log.Record
	record.SetBody(attribute.StringValue("test"))
	otel.GetLoggerProvider().Logger("test").Emit(t.Context(), record)

	// 止めるときに、送り切れていないデータを送る。
	if err := shutdown(t.Context()); err != nil {
		t.Fatalf("止められない: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	for _, path := range []string{"/otlp/v1/traces", "/otlp/v1/metrics", "/otlp/v1/logs"} {
		if _, ok := bodies[path]; !ok {
			t.Errorf("%s に送られていない", path)
		}
	}

	var req coltracepb.ExportTraceServiceRequest
	if err := proto.Unmarshal(bodies["/otlp/v1/traces"], &req); err != nil {
		t.Fatalf("トレースを読めない: %v", err)
	}

	resourceSpans := req.GetResourceSpans()
	if len(resourceSpans) != 1 {
		t.Fatalf("ResourceSpans = %d 件, want 1 件", len(resourceSpans))
	}

	// OTEL_RESOURCE_ATTRIBUTES は読まず、service.name だけを送る。
	got := map[string]string{}
	for _, attr := range resourceSpans[0].GetResource().GetAttributes() {
		got[attr.GetKey()] = attr.GetValue().GetStringValue()
	}

	want := map[string]string{string(semconv.ServiceNameKey): serviceName}
	if !maps.Equal(got, want) {
		t.Errorf("リソースの属性 = %v, want %v", got, want)
	}
}
