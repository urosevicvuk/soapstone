package httpapi

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/urosevicvuk/soapstone/internal/store"
)

func TestMetrics(t *testing.T) {
	s := newTestServer()
	do(s, "GET", "/api/messages", "")
	do(s, "POST", "/api/messages", `{"author":"Ana","text":"Try jumping"}`)
	do(s, "GET", "/nope", "")
	do(s, "BREW", "/api/messages", "")

	rec := do(s, "GET", "/metrics", "")
	if rec.Code != 200 {
		t.Fatalf("GET /metrics status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`soapstone_http_requests_total{code="200",method="GET",route="GET /api/messages"} 1`,
		`soapstone_http_requests_total{code="201",method="POST",route="POST /api/messages"} 1`,
		`soapstone_http_requests_total{code="404",method="GET",route="unmatched"} 1`,
		`soapstone_http_requests_total{code="405",method="OTHER",route="unmatched"} 1`,
		`soapstone_http_request_duration_seconds_bucket{method="GET",route="GET /api/messages",le="0.25"} 1`,
		`soapstone_messages_created_total 1`,
		`soapstone_build_info{commit="unknown",version="dev"} 1`,
		`soapstone_chaos_error_rate 0`,
		`go_goroutines`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics has no %q", want)
		}
	}
}

func TestChaosErrors(t *testing.T) {
	s := New(store.NewMemory(), slog.New(slog.DiscardHandler), "tomato", Chaos{ErrorRate: 1})

	// Sve /api rute padaju, a ostale rade, inače bi probe restartovale pod.
	for _, target := range []string{"/api/messages", "/api/messages/1"} {
		if rec := do(s, "GET", target, ""); rec.Code != 500 || !strings.Contains(rec.Body.String(), "chaos") {
			t.Errorf("GET %s = %d %s, want 500 from chaos", target, rec.Code, rec.Body)
		}
	}
	for _, target := range []string{"/healthz", "/readyz", "/version", "/metrics", "/"} {
		if rec := do(s, "GET", target, ""); rec.Code != 200 {
			t.Errorf("GET %s = %d, want 200 even with chaos", target, rec.Code)
		}
	}

	// Namerna greška se broji pod pravom rutom, ne kao unmatched.
	body := do(s, "GET", "/metrics", "").Body.String()
	want := `soapstone_http_requests_total{code="500",method="GET",route="GET /api/messages"} 1`
	if !strings.Contains(body, want) || !strings.Contains(body, "soapstone_chaos_error_rate 1") {
		t.Errorf("/metrics does not show the injected errors:\n%s", want)
	}
}

func TestChaosLatency(t *testing.T) {
	const delay = 50 * time.Millisecond
	s := New(store.NewMemory(), slog.New(slog.DiscardHandler), "tomato", Chaos{Latency: delay})

	start := time.Now()
	if rec := do(s, "GET", "/api/messages", ""); rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if d := time.Since(start); d < delay {
		t.Errorf("/api/messages took %v, want at least %v", d, delay)
	}

	start = time.Now()
	do(s, "GET", "/healthz", "")
	if d := time.Since(start); d >= delay {
		t.Errorf("/healthz took %v, chaos must not slow it down", d)
	}
}
