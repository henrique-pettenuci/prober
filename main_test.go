package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func setGinMode() {
	gin.SetMode(gin.TestMode)
	gin.DefaultWriter = io.Discard
}

func setupTestMetrics(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
	})
	m = setMetrics(provider.Meter(meterName))
	return reader
}

func collectMetrics(t *testing.T, reader *sdkmetric.ManualReader) metricdata.ResourceMetrics {
	t.Helper()

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	return rm
}

func findMetric(rm metricdata.ResourceMetrics, name string) (metricdata.Metrics, bool) {
	for _, scope := range rm.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name == name {
				return metric, true
			}
		}
	}
	return metricdata.Metrics{}, false
}

func int64SumValue(t *testing.T, rm metricdata.ResourceMetrics, name string) int64 {
	t.Helper()

	metric, ok := findMetric(rm, name)
	if !ok {
		return 0
	}
	sum, ok := metric.Data.(metricdata.Sum[int64])
	require.True(t, ok, "metric %s should be an int64 sum", name)

	var total int64
	for _, dp := range sum.DataPoints {
		total += dp.Value
	}
	return total
}

func requestCount(t *testing.T, rm metricdata.ResourceMetrics, method, endpoint, statusCode string) int64 {
	t.Helper()

	metric, ok := findMetric(rm, requestCounterName)
	if !ok {
		return 0
	}
	sum, ok := metric.Data.(metricdata.Sum[int64])
	require.True(t, ok)

	for _, dp := range sum.DataPoints {
		gotMethod, _ := dp.Attributes.Value(attribute.Key("method"))
		gotEndpoint, _ := dp.Attributes.Value(attribute.Key("endpoint"))
		gotStatus, _ := dp.Attributes.Value(attribute.Key("statusCode"))
		if gotMethod.AsString() == method && gotEndpoint.AsString() == endpoint && gotStatus.AsString() == statusCode {
			return dp.Value
		}
	}
	return 0
}

func newMetricsRouter() *gin.Engine {
	router := gin.Default()
	router.Use(metricsMiddleware())
	return router
}

func writeTempCert(t *testing.T) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "prober-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)

	path := t.TempDir() + "/ca.pem"
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644))
	return path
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
	setupTestMetrics(t)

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
	setupTestMetrics(t)

	router := gin.Default()
	router.GET("/delay/:seconds", delayRequest)

	req, _ := http.NewRequest("GET", "/delay/invalid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid delay value")
}

func BenchmarkDelayRequest(b *testing.B) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	m = setMetrics(provider.Meter(meterName))
	b.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
	})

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
	setupTestMetrics(t)

	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	inShutdown.Store(false)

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

	inShutdown.Store(false)
}

func TestGraceDelayRequestNoShutdown(t *testing.T) {
	setGinMode()
	setupTestMetrics(t)

	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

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
	setupTestMetrics(t)

	router := gin.Default()
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	req, _ := http.NewRequest("GET", "/graceDelay/invalid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid delay value")
}

func BenchmarkGraceDelayRequest(b *testing.B) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	m = setMetrics(provider.Meter(meterName))
	b.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
	})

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
	os.Setenv(startupProbeDelayEnv, "3")
	os.Setenv(readinessProbeDelayEnv, "6")
	os.Setenv(livenessProbeDelayEnv, "9")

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
	os.Unsetenv(startupProbeDelayEnv)
	os.Unsetenv(readinessProbeDelayEnv)
	os.Unsetenv(livenessProbeDelayEnv)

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

func TestSetProbeDelay(t *testing.T) {
	tests := []struct {
		name     string
		envValue string
		want     time.Duration
	}{
		{name: "zero", envValue: "0", want: 0},
		{name: "within former 8-bit range", envValue: "127", want: 127 * time.Second},
		{name: "above former 8-bit max", envValue: "128", want: 128 * time.Second},
		{name: "multi-minute delay", envValue: "300", want: 300 * time.Second},
		{name: "invalid string", envValue: "invalid", want: 0},
		{name: "negative", envValue: "-1", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := setProbeDelay(startupProbeDelayEnv, tt.envValue)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.envValue, os.Getenv(startupProbeDelayEnv))
		})
	}
}

// setMetrics
func TestSetMetrics(t *testing.T) {
	setupTestMetrics(t)

	assert.NotNil(t, m)
	assert.NotNil(t, m.requestCounter)
	assert.NotNil(t, m.activeRequests)
}

func TestMetricsRouteRemoved(t *testing.T) {
	setGinMode()
	setupTestMetrics(t)

	router := newMetricsRouter()
	router.GET("/startup", probeHandler(0))
	router.GET("/readiness", probeHandler(0))
	router.GET("/liveness", probeHandler(0))
	router.POST("/config", postConfigs)
	router.GET("/delay/:seconds", delayRequest)
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	req, _ := http.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestProbeEndpointsAreCounted(t *testing.T) {
	setGinMode()
	reader := setupTestMetrics(t)

	router := newMetricsRouter()
	router.GET("/startup", probeHandler(0))
	router.GET("/readiness", probeHandler(0))
	router.GET("/liveness", probeHandler(0))

	for _, path := range []string{"/startup", "/readiness", "/liveness"} {
		req, _ := http.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}

	rm := collectMetrics(t, reader)
	assert.Equal(t, int64(1), requestCount(t, rm, "GET", "/startup", "200"))
	assert.Equal(t, int64(1), requestCount(t, rm, "GET", "/readiness", "200"))
	assert.Equal(t, int64(1), requestCount(t, rm, "GET", "/liveness", "200"))
	assert.Equal(t, int64(0), int64SumValue(t, rm, activeRequestsName))
}

func TestActiveRequestsMetric(t *testing.T) {
	reader := setupTestMetrics(t)

	setGinMode()
	router := newMetricsRouter()
	router.GET("/delay/:seconds", delayRequest)

	done := make(chan bool)
	go func() {
		req, _ := http.NewRequest("GET", "/delay/1", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		done <- true
	}()

	time.Sleep(100 * time.Millisecond)

	rm := collectMetrics(t, reader)
	assert.Equal(t, int64(1), int64SumValue(t, rm, activeRequestsName))

	<-done

	rm = collectMetrics(t, reader)
	assert.Equal(t, int64(0), int64SumValue(t, rm, activeRequestsName))
}

func TestRequestCounterMetric(t *testing.T) {
	reader := setupTestMetrics(t)

	setGinMode()
	router := newMetricsRouter()
	router.GET("/delay/:seconds", delayRequest)

	req, _ := http.NewRequest("GET", "/delay/0", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	rm := collectMetrics(t, reader)
	assert.Equal(t, int64(1), requestCount(t, rm, "GET", "/delay/:seconds", "200"))
}

func TestMetricsMiddlewareCountsErrorResponses(t *testing.T) {
	reader := setupTestMetrics(t)

	setGinMode()
	router := newMetricsRouter()
	router.GET("/delay/:seconds", delayRequest)
	router.POST("/config", postConfigs)

	req, _ := http.NewRequest("GET", "/delay/invalid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	req, _ = http.NewRequest("POST", "/config", strings.NewReader(`{"startup":`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	rm := collectMetrics(t, reader)
	assert.Equal(t, int64(1), requestCount(t, rm, "GET", "/delay/:seconds", "400"))
	assert.Equal(t, int64(1), requestCount(t, rm, "POST", "/config", "400"))
}

func TestConfigAndGraceDelayRequestMetrics(t *testing.T) {
	reader := setupTestMetrics(t)

	setGinMode()
	router := newMetricsRouter()
	router.POST("/config", postConfigs)
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	body := `{"startup":"0","readiness":"0","liveness":"0"}`
	req, _ := http.NewRequest("POST", "/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusCreated, w.Code)

	req, _ = http.NewRequest("GET", "/graceDelay/0", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	rm := collectMetrics(t, reader)
	assert.Equal(t, int64(1), requestCount(t, rm, "POST", "/config", "201"))
	assert.Equal(t, int64(1), requestCount(t, rm, "GET", "/graceDelay/:seconds", "200"))
}

func TestInitMeterProviderDefault(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "200")
	t.Setenv("OTEL_METRIC_EXPORT_TIMEOUT", "200")
	t.Setenv("OTEL_SERVICE_NAME", "prober-test")

	mp := initMeterProvider(context.Background())
	require.NotNil(t, mp)
	t.Cleanup(func() {
		_ = mp.Shutdown(context.Background())
	})

	metrics := setMetrics(mp.Meter(meterName))
	assert.NotNil(t, metrics.requestCounter)
	assert.NotNil(t, metrics.activeRequests)
}

func TestInitMeterProviderUnreachableCollector(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "200")
	t.Setenv("OTEL_METRIC_EXPORT_TIMEOUT", "200")

	mp := initMetrics(context.Background())
	require.NotNil(t, mp)
	require.NotNil(t, m)

	assert.NotPanics(t, func() {
		m.activeRequests.Add(context.Background(), 1)
		m.requestCounter.Add(context.Background(), 1)
		m.activeRequests.Add(context.Background(), -1)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = mp.Shutdown(ctx)
}

func TestInitMeterProviderExporterError(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", writeTempCert(t))

	mp := initMeterProvider(context.Background())
	require.NotNil(t, mp)
	t.Cleanup(func() {
		_ = mp.Shutdown(context.Background())
	})

	metrics := setMetrics(mp.Meter(meterName))
	assert.NotNil(t, metrics.requestCounter)
	assert.NotNil(t, metrics.activeRequests)
}

// gracefulShutdown
func TestGracefulShutdownFunction(t *testing.T) {
	setGinMode()
	router := gin.Default()
	srv := &http.Server{
		Addr:    ":0",
		Handler: router,
	}

	mp := sdkmetric.NewMeterProvider()
	shutdownFunc := gracefulShutdown(srv, mp)
	assert.NotNil(t, shutdownFunc)

	assert.NotPanics(t, func() {
		shutdownFunc("test shutdown")
	})
}

func TestGracefulShutdownWithError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.Default()

	srv := &http.Server{
		Addr:    ":0",
		Handler: router,
	}

	srv.Close()

	shutdownFunc := gracefulShutdown(srv, nil)

	assert.NotPanics(t, func() {
		shutdownFunc("test error shutdown")
	})
}

func TestGracefulShutdownMeterProviderError(t *testing.T) {
	setGinMode()
	router := gin.Default()
	srv := &http.Server{
		Addr:    ":0",
		Handler: router,
	}

	mp := sdkmetric.NewMeterProvider()
	require.NoError(t, mp.Shutdown(context.Background()))

	shutdownFunc := gracefulShutdown(srv, mp)
	assert.NotPanics(t, func() {
		shutdownFunc("meter provider already shut down")
	})
}

// postConfigs
func TestPostConfigs(t *testing.T) {
	setGinMode()
	setupTestMetrics(t)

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
	setupTestMetrics(t)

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
	setupTestMetrics(t)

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
	assert.Equal(t, time.Duration(0), startupProbeDelay)
	assert.Equal(t, 10*time.Second, readinessProbeDelay)
	assert.Equal(t, 15*time.Second, livenessProbeDelay)
}

func BenchmarkPostConfigs(b *testing.B) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	m = setMetrics(provider.Meter(meterName))
	b.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
	})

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
	shutdownFunc := gracefulShutdown(srv, sdkmetric.NewMeterProvider())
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

func configureUnreachableOTLP(t *testing.T) {
	t.Helper()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "200")
	t.Setenv("OTEL_METRIC_EXPORT_TIMEOUT", "200")
}

// main
func TestMainListenErrorShutsDown(t *testing.T) {
	configureUnreachableOTLP(t)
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
	configureUnreachableOTLP(t)
	requirePort8080Free(t)
	waitForPortFree(t, ":8080", 2*time.Second)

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

	metricsResp, err := http.Get("http://127.0.0.1:8080/metrics")
	require.NoError(t, err)
	defer metricsResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, metricsResp.StatusCode)

	delayResp, err := http.Get("http://127.0.0.1:8080/delay/0")
	require.NoError(t, err)
	defer delayResp.Body.Close()
	assert.Equal(t, http.StatusOK, delayResp.StatusCode)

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
