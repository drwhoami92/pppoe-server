package api

import (
	"log"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// Metric for online PPPoE sessions
	OnlineUsers = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "isp_active_pppoe_sessions",
		Help: "Current total active PPPoE sessions managed by accel-ppp.",
	})

	// Metric for total incoming radius authentication requests
	RadiusAuthRequests = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "isp_radius_auth_total",
			Help: "Total RADIUS authentication attempts.",
		},
		[]string{"status"}, // e.g. "accepted", "rejected"
	)

	// Metric for Uplink Bandwidth (mock/aggregation example)
	UplinkTraffic = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "isp_uplink_bytes_total",
			Help: "Total bytes transmitted across uplink via TC.",
		},
		[]string{"direction"}, // "rx", "tx"
	)
)

func init() {
	// Register metrics with Prometheus's default registry
	prometheus.MustRegister(OnlineUsers)
	prometheus.MustRegister(RadiusAuthRequests)
	prometheus.MustRegister(UplinkTraffic)

	// Set some initial values
	OnlineUsers.Set(14205) // In production, query this from Redis/Postgres
}

// MetricsHandler wraps the standard PromHTTP handler
func MetricsHandler() http.Handler {
	log.Println("Prometheus Metrics Exporter initialized on /metrics")
	return promhttp.Handler()
}
