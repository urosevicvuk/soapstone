package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/urosevicvuk/soapstone/internal/buildinfo"
)

// metrics su brojevi koje Prometheus čita sa GET /metrics. Svaki server ima
// svoj registry, a ne globalni, pa testovi mogu da prave više servera.
type metrics struct {
	requests        *prometheus.CounterVec
	duration        *prometheus.HistogramVec
	messagesCreated prometheus.Counter
	handler         http.Handler
}

func newMetrics(chaos Chaos) *metrics {
	m := &metrics{
		// Counter samo raste; koliko zahteva u sekundi, Prometheus računa
		// sam, sa rate(). Labele su ruta (šablon, ne pun path, da ih ne
		// bude milion) i status, pa se iz istog brojača vidi i udeo grešaka.
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "soapstone_http_requests_total",
			Help: "HTTP requests by method, route and status code.",
		}, []string{"method", "route", "code"}),

		// Histogram broji zahteve po kantama trajanja (do 5 ms, do 10 ms…),
		// a histogram_quantile() iz njih računa, na primer, p95.
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "soapstone_http_request_duration_seconds",
			Help:    "HTTP request duration by method and route.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),

		messagesCreated: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "soapstone_messages_created_total",
			Help: "Messages created by this process.",
		}),
	}

	// build_info je uvek 1; vrednost su labele, pa se na grafikonu vidi
	// koja verzija radi i kad se promenila.
	info := buildinfo.Get()
	buildInfo := prometheus.NewGauge(prometheus.GaugeOpts{
		Name:        "soapstone_build_info",
		Help:        "Always 1; the labels say which version is running.",
		ConstLabels: prometheus.Labels{"version": info.Version, "commit": info.Commit},
	})
	buildInfo.Set(1)

	// Chaos podešavanja kao gauge, da se na grafikonu vidi da je kvar
	// ubačen namerno, i od kada.
	chaosRate := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "soapstone_chaos_error_rate",
		Help: "Share of /api requests that fail on purpose (CHAOS_ERROR_RATE).",
	})
	chaosRate.Set(chaos.ErrorRate)
	chaosLatency := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "soapstone_chaos_latency_seconds",
		Help: "Delay added to /api requests on purpose (CHAOS_LATENCY_MS).",
	})
	chaosLatency.Set(chaos.Latency.Seconds())

	reg := prometheus.NewRegistry()
	reg.MustRegister(
		m.requests, m.duration, m.messagesCreated,
		buildInfo, chaosRate, chaosLatency,
		// go_* (gorutine, memorija, GC) i process_* (CPU, RSS, otvoreni
		// fajlovi): isto što ima skoro svaki Go servis.
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	m.handler = promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
	return m
}

// observe beleži jedan završen zahtev.
func (m *metrics) observe(method, route string, status int, d time.Duration) {
	method = knownMethod(method)
	m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.duration.WithLabelValues(method, route).Observe(d.Seconds())
}

// knownMethod pušta standardne HTTP metode, a sve ostalo svodi na OTHER.
// Metod bira klijent, pa bi izmišljeni metodi pravili nove serije bez kraja.
func knownMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	}
	return "OTHER"
}
