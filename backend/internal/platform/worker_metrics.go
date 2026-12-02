package platform

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// The optional worker exporter reuses the installation metrics identity and
// handler. No listener is enabled by default and no business API is registered.
func WorkerMetricsServer(store *Store) (*http.Server, error) {
	address := os.Getenv("NOC_WORKER_METRICS_ADDR")
	if address == "" {
		return nil, nil
	}
	host, portText, err := net.SplitHostPort(address)
	port, portErr := strconv.Atoi(portText)
	if err != nil || portErr != nil || port < 0 || port > 65535 || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("NOC_WORKER_METRICS_ADDR requires a literal loopback address and port")
	}
	if len(os.Getenv("NOC_METRICS_TOKEN")) < 24 || len(os.Getenv("NOC_METRICS_TOKEN")) > 128 {
		return nil, fmt.Errorf("worker metrics requires an installation NOC_METRICS_TOKEN of 24 to 128 bytes")
	}
	if store == nil {
		return nil, fmt.Errorf("worker metrics requires its own Store")
	}
	observer := &Server{Store: store, instrumentation: newProcessMetrics()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", observer.metrics)
	return &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}, nil
}
