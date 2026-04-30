package metrics

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// HTTP 请求指标
	HTTPRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ultrasound_http_requests_total",
			Help: "Total HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	HTTPRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ultrasound_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5},
		},
		[]string{"method", "path"},
	)

	// gRPC 指标
	GRPCFramesReceived = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ultrasound_grpc_frames_received_total",
			Help: "Total gRPC frames received from devices",
		},
		[]string{"device_id"},
	)

	GRPCFrameBytes = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "ultrasound_grpc_frame_bytes",
			Help:    "Size of received frames in bytes",
			Buckets: prometheus.ExponentialBuckets(256, 2, 12), // 256B ~ 1MB
		},
	)

	// 设备指标
	DevicesOnline = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "ultrasound_devices_online",
			Help: "Number of currently online devices",
		},
	)

	DeviceFrameBuffer = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "ultrasound_device_frame_buffer_usage",
			Help: "Current frame buffer channel usage",
		},
	)

	// AI 诊断指标
	DiagnosisTasksTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ultrasound_diagnosis_tasks_total",
			Help: "Total diagnosis tasks submitted",
		},
		[]string{"model_type", "status"},
	)

	DiagnosisLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ultrasound_diagnosis_latency_seconds",
			Help:    "Diagnosis task processing latency",
			Buckets: []float64{0.5, 1, 2, 5, 10, 30, 60},
		},
		[]string{"model_type"},
	)

	// Agent 调度指标
	AgentTaskQueueLength = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "ultrasound_agent_task_queue_length",
			Help: "Current task queue length in scheduler",
		},
	)

	AgentNodesActive = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "ultrasound_agent_nodes_active_tasks",
			Help: "Active tasks per agent node",
		},
		[]string{"agent_id"},
	)
)

func init() {
	prometheus.MustRegister(
		HTTPRequestsTotal,
		HTTPRequestDuration,
		GRPCFramesReceived,
		GRPCFrameBytes,
		DevicesOnline,
		DeviceFrameBuffer,
		DiagnosisTasksTotal,
		DiagnosisLatency,
		AgentTaskQueueLength,
		AgentNodesActive,
	)
}

// PrometheusMiddleware Gin 中间件 - 采集 HTTP 请求指标
func PrometheusMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		c.Next()

		duration := time.Since(start).Seconds()
		status := strconv.Itoa(c.Writer.Status())

		HTTPRequestsTotal.WithLabelValues(c.Request.Method, path, status).Inc()
		HTTPRequestDuration.WithLabelValues(c.Request.Method, path).Observe(duration)
	}
}

// MetricsHandler 返回 Prometheus 指标 handler
func MetricsHandler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}
