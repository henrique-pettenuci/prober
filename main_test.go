package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setGinMode() {
	gin.SetMode(gin.TestMode)
	gin.DefaultWriter = io.Discard
}

// probeHandler
func TestProbeHandlerFunction(t *testing.T) {
	setGinMode()
	router := gin.Default()

	delay := 100 * time.Millisecond
	handler := probeHandler(delay)
	router.GET("/test", handler)

	req, _ := http.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	start := time.Now()
	router.ServeHTTP(w, req)
	duration := time.Since(start)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "null", w.Body.String())
	assert.GreaterOrEqual(t, duration, delay)
}

func BenchmarkProbeHandlerFunction(b *testing.B) {
	setGinMode()
	router := gin.Default()
	router.GET("/test", probeHandler(0))

	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

// delayRequest
func TestDelayRequest(t *testing.T) {
	setGinMode()

	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.GET("/delay/:seconds", delayRequest)

	req, _ := http.NewRequest("GET", "/delay/1", nil)
	w := httptest.NewRecorder()
	start := time.Now()
	router.ServeHTTP(w, req)
	duration := time.Since(start)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, `{"message":1}`, w.Body.String())
	assert.GreaterOrEqual(t, duration, 1*time.Second)
}

func TestDelayRequestInvalidValue(t *testing.T) {
	setGinMode()

	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.GET("/delay/:seconds", delayRequest)

	req, _ := http.NewRequest("GET", "/delay/invalid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid delay value")
}

func BenchmarkDelayRequest(b *testing.B) {
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	setGinMode()
	router := gin.Default()
	router.GET("/delay/:seconds", delayRequest)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest("GET", "/delay/0", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

// graceDelayRequest
func TestGraceDelayRequestWithShutdown(t *testing.T) {
	setGinMode()

	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	// Reset inShutdown before test
	inShutdown.Store(false)

	// Simulate a shutdown signal after 500ms
	go func() {
		time.Sleep(500 * time.Millisecond)
		inShutdown.Store(true)
	}()

	req, _ := http.NewRequest("GET", "/graceDelay/2", nil)
	w := httptest.NewRecorder()
	start := time.Now()
	router.ServeHTTP(w, req)
	duration := time.Since(start)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, `{"message":1}`, w.Body.String())
	assert.GreaterOrEqual(t, duration, 500*time.Millisecond)
	assert.Less(t, duration, 2*time.Second)

	// Reset inShutdown for other tests
	inShutdown.Store(false)
}

func TestGraceDelayRequestNoShutdown(t *testing.T) {
	setGinMode()
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	// Reset inShutdown before test
	inShutdown.Store(false)

	req, _ := http.NewRequest("GET", "/graceDelay/1", nil)
	w := httptest.NewRecorder()
	start := time.Now()
	router.ServeHTTP(w, req)
	duration := time.Since(start)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, `{"message":1}`, w.Body.String())
	assert.GreaterOrEqual(t, duration, 1*time.Second)
}

func TestGraceDelayRequestInvalidValue(t *testing.T) {
	setGinMode()
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	req, _ := http.NewRequest("GET", "/graceDelay/invalid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid delay value")
}

func BenchmarkGraceDelayRequest(b *testing.B) {
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	setGinMode()
	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest("GET", "/graceDelay/0", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

// initProbes | setProbeDelay
func TestInitProbes(t *testing.T) {
	// Test that environment variables are properly read on startup
	os.Setenv(startupProbeDelayEnv, "3")
	os.Setenv(readinessProbeDelayEnv, "6")
	os.Setenv(livenessProbeDelayEnv, "9")

	// Reset global variables to test initialization
	startupProbeDelay = 0
	readinessProbeDelay = 0
	livenessProbeDelay = 0

	initProbes()
	assert.Equal(t, 3*time.Second, startupProbeDelay)
	assert.Equal(t, 6*time.Second, readinessProbeDelay)
	assert.Equal(t, 9*time.Second, livenessProbeDelay)
	assert.Equal(t, "3", os.Getenv("STARTUP_PROBE_DELAY"))
	assert.Equal(t, "6", os.Getenv("READINESS_PROBE_DELAY"))
	assert.Equal(t, "9", os.Getenv("LIVENESS_PROBE_DELAY"))

}

func TestInitProbesWithoutEnv(t *testing.T) {
	// Test that environment variables are properly read on startup
	os.Unsetenv(startupProbeDelayEnv)
	os.Unsetenv(readinessProbeDelayEnv)
	os.Unsetenv(livenessProbeDelayEnv)

	// Reset global variables to test initialization
	startupProbeDelay = 0
	readinessProbeDelay = 0
	livenessProbeDelay = 0

	initProbes()
	assert.Equal(t, 0*time.Second, startupProbeDelay)
	assert.Equal(t, 0*time.Second, readinessProbeDelay)
	assert.Equal(t, 0*time.Second, livenessProbeDelay)
	assert.Equal(t, "0", os.Getenv("STARTUP_PROBE_DELAY"))
	assert.Equal(t, "0", os.Getenv("READINESS_PROBE_DELAY"))
	assert.Equal(t, "0", os.Getenv("LIVENESS_PROBE_DELAY"))
}

// setMetrics
func TestSetMetrics(t *testing.T) {
	promRegistry := prometheus.NewRegistry()
	metrics := setMetrics(promRegistry)

	assert.NotNil(t, metrics)
	assert.NotNil(t, metrics.requestCounter)
	assert.NotNil(t, metrics.activeRequests)
}

// metrics
func TestMetricsEndpoint(t *testing.T) {
	setGinMode()
	router := gin.Default()

	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	// Make a request to increment the counter so it appears in metrics
	router.GET("/test", func(c *gin.Context) {
		m.requestCounter.WithLabelValues("GET", "/test", "200").Inc()
		c.JSON(http.StatusOK, gin.H{"message": "test"})
	})
	router.GET("/metrics", gin.WrapH(promhttp.HandlerFor(promRegistry, promhttp.HandlerOpts{})))

	// First make a test request to generate some metrics
	req, _ := http.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Now check the metrics endpoint
	req, _ = http.NewRequest("GET", "/metrics", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "http_requests_total")
	assert.Contains(t, w.Body.String(), "active_requests")
}

func TestActiveRequestsMetric(t *testing.T) {
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	setGinMode()
	router := gin.Default()
	router.GET("/delay/:seconds", delayRequest)

	// Start a request in a goroutine that will take some time
	done := make(chan bool)
	go func() {
		req, _ := http.NewRequest("GET", "/delay/1", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		done <- true
	}()

	// Give the request time to start and increment the active requests counter
	time.Sleep(100 * time.Millisecond)

	// Check that active requests metric is greater than 0
	metricFamilies, err := promRegistry.Gather()
	assert.NoError(t, err)

	var activeRequestsValue float64
	for _, mf := range metricFamilies {
		if *mf.Name == "active_requests" {
			activeRequestsValue = *mf.Metric[0].Gauge.Value
			break
		}
	}

	// The active requests should be 1 while the request is processing
	assert.Equal(t, float64(1), activeRequestsValue)

	// Wait for the request to complete
	<-done

	// After completion, active requests should be back to 0
	metricFamilies, err = promRegistry.Gather()
	assert.NoError(t, err)

	for _, mf := range metricFamilies {
		if *mf.Name == "active_requests" {
			activeRequestsValue = *mf.Metric[0].Gauge.Value
			break
		}
	}
	assert.Equal(t, float64(0), activeRequestsValue)
}

func TestRequestCounterMetric(t *testing.T) {
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	setGinMode()
	router := gin.Default()
	router.GET("/delay/:seconds", delayRequest)

	// Make a request
	req, _ := http.NewRequest("GET", "/delay/0", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Check that request counter metric was incremented
	metricFamilies, err := promRegistry.Gather()
	assert.NoError(t, err)

	var requestCounterValue float64
	for _, mf := range metricFamilies {
		if *mf.Name == "http_requests_total" {
			for _, metric := range mf.Metric {
				// Find the metric with the right labels
				labels := make(map[string]string)
				for _, label := range metric.Label {
					labels[*label.Name] = *label.Value
				}
				if labels["method"] == "GET" && labels["endpoint"] == "/delay/:seconds" && labels["statusCode"] == "200" {
					requestCounterValue = *metric.Counter.Value
					break
				}
			}
			break
		}
	}
	assert.Equal(t, float64(1), requestCounterValue)
}

// gracefulShutdown
func TestGracefulShutdownFunction(t *testing.T) {
	// This test verifies the gracefulShutdown function returns a proper closure
	setGinMode()
	router := gin.Default()
	srv := &http.Server{
		Addr:    ":0", // Use any available port
		Handler: router,
	}

	shutdownFunc := gracefulShutdown(srv)
	assert.NotNil(t, shutdownFunc)

	// Test that calling the shutdown function doesn't panic
	assert.NotPanics(t, func() {
		shutdownFunc("test shutdown")
	})
}

func TestGracefulShutdownWithError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.Default()

	// Create a server that's already closed to trigger an error
	srv := &http.Server{
		Addr:    ":0",
		Handler: router,
	}

	// Close the server before calling shutdown to trigger an error path
	srv.Close()

	shutdownFunc := gracefulShutdown(srv)

	// This should not panic even with a closed server
	assert.NotPanics(t, func() {
		shutdownFunc("test error shutdown")
	})
}

// postConfigs
func TestPostConfigs(t *testing.T) {
	setGinMode()

	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.POST("/config", postConfigs)

	body := `{"startup":"5","readiness":"10","liveness":"15"}`
	req, _ := http.NewRequest("POST", "/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, `{"startup":"5","readiness":"10","liveness":"15"}`, w.Body.String())
	assert.Equal(t, "5", os.Getenv("STARTUP_PROBE_DELAY"))
	assert.Equal(t, "10", os.Getenv("READINESS_PROBE_DELAY"))
	assert.Equal(t, "15", os.Getenv("LIVENESS_PROBE_DELAY"))
	assert.Equal(t, 5*time.Second, startupProbeDelay)
	assert.Equal(t, 10*time.Second, readinessProbeDelay)
	assert.Equal(t, 15*time.Second, livenessProbeDelay)
}

func TestPostConfigsInvalidJSON(t *testing.T) {
	setGinMode()
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	router := gin.Default()
	router.POST("/config", postConfigs)

	body := `{"startup":"5","readiness":"10","liveness":}`
	req, _ := http.NewRequest("POST", "/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid JSON")
}

func TestPostConfigsWithInvalidDelayValues(t *testing.T) {
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	setGinMode()
	router := gin.Default()
	router.POST("/config", postConfigs)

	body := `{"startup":"invalid","readiness":"10","liveness":"15"}`
	req, _ := http.NewRequest("POST", "/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, `{"startup":"invalid","readiness":"10","liveness":"15"}`, w.Body.String())
	// Invalid values should result in 0 duration
	assert.Equal(t, time.Duration(0), startupProbeDelay)
	assert.Equal(t, 10*time.Second, readinessProbeDelay)
	assert.Equal(t, 15*time.Second, livenessProbeDelay)
}

func BenchmarkPostConfigs(b *testing.B) {
	// Initialize prometheus registry and metrics
	promRegistry := prometheus.NewRegistry()
	m = setMetrics(promRegistry)

	setGinMode()
	router := gin.Default()
	router.POST("/config", postConfigs)

	body := `{"startup":"1","readiness":"2","liveness":"3"}`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest("POST", "/config", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

// gracefulShutdown error branch
type closeErrorListener struct {
	net.Listener
}

func (l closeErrorListener) Close() error {
	_ = l.Listener.Close()
	return errors.New("listener close failed")
}

func TestGracefulShutdownServerError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := &http.Server{Handler: http.NewServeMux()}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(closeErrorListener{ln})
	}()

	require.Eventually(t, func() bool {
		conn, dialErr := net.DialTimeout("tcp", ln.Addr().String(), 50*time.Millisecond)
		if dialErr != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, 2*time.Second, 10*time.Millisecond)

	inShutdown.Store(false)
	shutdownFunc := gracefulShutdown(srv)
	assert.NotPanics(t, func() {
		shutdownFunc("listener close failure")
	})
	assert.True(t, inShutdown.Load())

	select {
	case <-serveErr:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop after graceful shutdown")
	}

	inShutdown.Store(false)
}

func waitForTCP(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	require.Eventually(t, func() bool {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, timeout, 10*time.Millisecond)
}

func waitForPortFree(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	require.Eventually(t, func() bool {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return false
		}
		_ = ln.Close()
		return true
	}, timeout, 10*time.Millisecond)
}

func requirePort8080Free(t *testing.T) {
	t.Helper()
	ln, err := net.Listen("tcp", ":8080")
	require.NoError(t, err, "main() binds :8080")
	require.NoError(t, ln.Close())
}

func resetMainSignals() {
	signal.Reset(syscall.SIGINT, syscall.SIGTERM)
}

// main
func TestMainListenErrorShutsDown(t *testing.T) {
	requirePort8080Free(t)

	ln, err := net.Listen("tcp", ":8080")
	require.NoError(t, err)
	defer ln.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		main()
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("main() did not exit after ListenAndServe failed")
	}

	resetMainSignals()
	inShutdown.Store(false)
}

func TestMainStartsAndShutsDownOnSignal(t *testing.T) {
	requirePort8080Free(t)
	waitForPortFree(t, ":8080", 2*time.Second)

	// Keep the test process alive if SIGTERM arrives before main registers.
	guard := make(chan os.Signal, 1)
	signal.Notify(guard, syscall.SIGINT, syscall.SIGTERM)
	defer func() {
		signal.Stop(guard)
		resetMainSignals()
		inShutdown.Store(false)
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		main()
	}()

	waitForTCP(t, "127.0.0.1:8080", 5*time.Second)

	resp, err := http.Get("http://127.0.0.1:8080/liveness")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	require.Eventually(t, func() bool {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {
		case <-done:
			return true
		default:
			return false
		}
	}, 5*time.Second, 50*time.Millisecond)

	assert.True(t, inShutdown.Load())
	waitForPortFree(t, ":8080", 2*time.Second)
}
