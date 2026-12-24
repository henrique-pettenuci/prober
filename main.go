package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

const (
	startupProbeDelayEnv   = "STARTUP_PROBE_DELAY"
	readinessProbeDelayEnv = "READINESS_PROBE_DELAY"
	livenessProbeDelayEnv  = "LIVENESS_PROBE_DELAY"
	meterName              = "github.com/henrique-pettenuci/probe"
	requestCounterName     = "http.server.requests"
	activeRequestsName     = "http.server.active_requests"
)

var (
	inShutdown          atomic.Bool
	m                   *metrics
	startupProbeDelay   time.Duration = 0
	readinessProbeDelay time.Duration = 0
	livenessProbeDelay  time.Duration = 0
)

type metrics struct {
	activeRequests metric.Int64UpDownCounter
	requestCounter metric.Int64Counter
}

type configs struct {
	Startup   string `json:"startup"`
	Readiness string `json:"readiness"`
	Liveness  string `json:"liveness"`
}

func initProbes() {
	startupProbeDelayEnvValue, exists := os.LookupEnv(startupProbeDelayEnv)
	if !exists {
		startupProbeDelayEnvValue = "0"
	}
	startupProbeDelay = setProbeDelay(startupProbeDelayEnv, startupProbeDelayEnvValue)

	readinessProbeDelayEnvValue, exists := os.LookupEnv(readinessProbeDelayEnv)
	if !exists {
		readinessProbeDelayEnvValue = "0"
	}
	readinessProbeDelay = setProbeDelay(readinessProbeDelayEnv, readinessProbeDelayEnvValue)

	livenessProbeDelayEnvValue, exists := os.LookupEnv(livenessProbeDelayEnv)
	if !exists {
		livenessProbeDelayEnvValue = "0"
	}
	livenessProbeDelay = setProbeDelay(livenessProbeDelayEnv, livenessProbeDelayEnvValue)
}

func setProbeDelay(probeEnv string, envValue string) time.Duration {
	os.Setenv(probeEnv, envValue)
	delay, err := strconv.ParseInt(envValue, 10, 8)
	if err != nil {
		log.Printf("Invalid delay value for %s: %v", probeEnv, err)
		return 0
	}
	return time.Duration(delay) * time.Second
}

func probeHandler(probeDelay time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		time.Sleep(probeDelay)
		c.JSON(http.StatusOK, nil)
	}
}

func (mtr *metrics) recordRequest(ctx context.Context, method, endpoint, statusCode string) {
	mtr.requestCounter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("method", method),
		attribute.String("endpoint", endpoint),
		attribute.String("statusCode", statusCode),
	))
}

func postConfigs(c *gin.Context) {
	m.activeRequests.Add(c.Request.Context(), 1)
	defer m.activeRequests.Add(c.Request.Context(), -1)

	var newConfigs configs
	if err := c.BindJSON(&newConfigs); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON"})
		return
	}

	// Update the probe delay variables
	startupProbeDelay = setProbeDelay(startupProbeDelayEnv, newConfigs.Startup)
	readinessProbeDelay = setProbeDelay(readinessProbeDelayEnv, newConfigs.Readiness)
	livenessProbeDelay = setProbeDelay(livenessProbeDelayEnv, newConfigs.Liveness)

	c.JSON(http.StatusCreated, newConfigs)
	m.recordRequest(c.Request.Context(), "POST", "/config", strconv.Itoa(c.Writer.Status()))
}

func delayRequest(c *gin.Context) {
	m.activeRequests.Add(c.Request.Context(), 1)
	defer m.activeRequests.Add(c.Request.Context(), -1)

	delay, err := strconv.ParseInt(c.Param("seconds"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid delay value"})
		return
	}
	time.Sleep(time.Duration(delay) * time.Second)

	c.JSON(http.StatusOK, gin.H{"message": delay})
	m.recordRequest(c.Request.Context(), c.Request.Method, c.FullPath(), strconv.Itoa(c.Writer.Status()))
}

func graceDelayRequest(c *gin.Context) {
	m.activeRequests.Add(c.Request.Context(), 1)
	defer m.activeRequests.Add(c.Request.Context(), -1)

	delay, err := strconv.ParseUint(c.Param("seconds"), 10, 16)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid delay value"})
		return
	}
	var delayInc uint64 = 0

	if delay > 0 {
		for delayInc < delay {
			delayInc++
			time.Sleep(1 * time.Second)

			if inShutdown.Load() {
				break
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": delayInc})
	m.recordRequest(c.Request.Context(), c.Request.Method, c.FullPath(), strconv.Itoa(c.Writer.Status()))
}

func setMetrics(meter metric.Meter) *metrics {
	requestCounter, _ := meter.Int64Counter(
		requestCounterName,
		metric.WithDescription("Number of HTTP requests"),
		metric.WithUnit("{request}"),
	)
	activeRequests, _ := meter.Int64UpDownCounter(
		activeRequestsName,
		metric.WithDescription("Number of active requests"),
		metric.WithUnit("{request}"),
	)

	return &metrics{
		requestCounter: requestCounter,
		activeRequests: activeRequests,
	}
}

func initMeterProvider(ctx context.Context) *sdkmetric.MeterProvider {
	exporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		log.Printf("Failed to create OTLP metric exporter: %v", err)
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(resource.Default()))
		otel.SetMeterProvider(mp)
		return mp
	}

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter)),
		sdkmetric.WithResource(resource.Default()),
	)
	otel.SetMeterProvider(mp)
	return mp
}

func initMetrics(ctx context.Context) *sdkmetric.MeterProvider {
	mp := initMeterProvider(ctx)
	m = setMetrics(mp.Meter(meterName))
	return mp
}

func main() {
	initProbes()

	gin.SetMode(gin.ReleaseMode)
	router := gin.Default()

	mp := initMetrics(context.Background())

	// Probes
	router.GET("/startup", probeHandler(startupProbeDelay))
	router.GET("/readiness", probeHandler(readinessProbeDelay))
	router.GET("/liveness", probeHandler(livenessProbeDelay))
	// Config
	router.POST("/config", postConfigs)

	// Request Delay
	router.GET("/delay/:seconds", delayRequest)
	router.GET("/graceDelay/:seconds", graceDelayRequest)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: router,
	}

	srvErrs := make(chan error, 1)
	go func() {
		srvErrs <- srv.ListenAndServe()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	shutdown := gracefulShutdown(srv, mp)

	select {
	case err := <-srvErrs:
		shutdown(err)
	case sig := <-quit:
		shutdown(sig)
	}

	log.Println("Server exiting")
}

func gracefulShutdown(srv *http.Server, mp *sdkmetric.MeterProvider) func(reason interface{}) {
	return func(reason interface{}) {
		inShutdown.Store(true)

		log.Println("Server shutdown: ", reason)

		ctx, cancel := context.WithTimeout(context.Background(), 260*time.Second)
		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			log.Println("Error to Gracefully shutdown server: ", err)
		}

		if mp != nil {
			if err := mp.Shutdown(ctx); err != nil {
				log.Println("Error shutting down meter provider: ", err)
			}
		}
	}
}
