package router

import (
	"net/http/pprof"
	"time"

	"ultrasound-platform/internal/agent"
	"ultrasound-platform/internal/auth"
	"ultrasound-platform/internal/device"
	"ultrasound-platform/internal/handler"
	"ultrasound-platform/internal/metrics"
	"ultrasound-platform/internal/middleware"
	"ultrasound-platform/internal/report"

	"github.com/gin-gonic/gin"
)

func Setup(deviceAgent *device.DeviceAgent, scheduler *agent.Scheduler, reportGen *report.Generator) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())
	r.Use(middleware.RequestID())
	r.Use(middleware.RequestLogger())
	r.Use(metrics.PrometheusMiddleware())

	// 限流：每 IP 每分钟 200 次
	limiter := middleware.NewRateLimiter(200, time.Minute)
	r.Use(limiter.Middleware())

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	r.GET("/", func(c *gin.Context) {
		c.File("web/index.html")
	})

	api := r.Group("/api/v1")
	authH := handler.NewAuthHandler(middleware.AuthService())
	api.POST("/auth/login", authH.Login)

	protected := api.Group("")
	protected.Use(middleware.RequireAuth())
	protected.GET("/auth/me", authH.Me)

	// 患者管理
	patientH := handler.NewPatientHandler()
	patients := protected.Group("/patients")
	patients.Use(middleware.RequireRoles(auth.RoleAdmin, auth.RoleDoctor))
	{
		patients.POST("", patientH.CreatePatient)
		patients.GET("", patientH.ListPatients)
		patients.GET("/:id", patientH.GetPatient)
		patients.PUT("/:id", patientH.UpdatePatient)
		patients.DELETE("/:id", patientH.DeletePatient)
	}

	// 设备管理
	deviceH := handler.NewDeviceHandler(deviceAgent)
	devices := protected.Group("/devices")
	devices.Use(middleware.RequireRoles(auth.RoleAdmin, auth.RoleDoctor, auth.RoleTechnician))
	{
		devices.POST("", deviceH.RegisterDevice)
		devices.POST("/:id/connect", deviceH.ConnectDevice)
		devices.GET("", deviceH.ListDevices)
		devices.GET("/:id/status", deviceH.GetDeviceStatus)
		devices.POST("/:id/sessions", deviceH.StartSession)
		devices.POST("/sessions/:session_id/dicom", deviceH.UploadSessionDICOM)
		devices.GET("/sessions", deviceH.ListSessions)
		devices.PUT("/sessions/:session_id/end", deviceH.EndSession)
	}

	// 诊断任务
	diagH := handler.NewDiagnosisHandler(scheduler)
	diagnosis := protected.Group("/diagnosis")
	diagnosis.Use(middleware.RequireRoles(auth.RoleAdmin, auth.RoleDoctor))
	{
		diagnosis.POST("", diagH.SubmitDiagnosis)
		diagnosis.GET("/:task_id", diagH.GetDiagnosisResult)
		diagnosis.GET("", diagH.ListDiagnosisTasks)
		diagnosis.GET("/stats", diagH.GetSchedulerStats)
	}

	// 报告管理
	reportH := handler.NewReportHandler(reportGen)
	reports := protected.Group("/reports")
	reports.Use(middleware.RequireRoles(auth.RoleAdmin, auth.RoleDoctor))
	{
		reports.POST("", reportH.GenerateReport)
		reports.GET("/:id", reportH.GetReport)
		reports.GET("", reportH.ListReports)
		reports.PUT("/:id/review", reportH.ReviewReport)
		reports.PUT("/:id/publish", reportH.PublishReport)
	}

	// WebSocket 实时推送
	wsH := handler.NewWebSocketHandler(deviceAgent)
	ws := r.Group("/ws")
	ws.Use(middleware.RequireAuth())
	{
		ws.GET("/devices", wsH.StreamDeviceStatus)
		ws.GET("/diagnosis", wsH.StreamDiagnosisUpdates)
	}

	// Prometheus 指标
	r.GET("/metrics", metrics.MetricsHandler())

	// pprof 性能分析
	debug := r.Group("/debug/pprof")
	{
		debug.GET("/", gin.WrapF(pprof.Index))
		debug.GET("/cmdline", gin.WrapF(pprof.Cmdline))
		debug.GET("/profile", gin.WrapF(pprof.Profile))
		debug.GET("/symbol", gin.WrapF(pprof.Symbol))
		debug.GET("/trace", gin.WrapF(pprof.Trace))
		debug.GET("/heap", gin.WrapH(pprof.Handler("heap")))
		debug.GET("/goroutine", gin.WrapH(pprof.Handler("goroutine")))
		debug.GET("/allocs", gin.WrapH(pprof.Handler("allocs")))
	}

	return r
}
