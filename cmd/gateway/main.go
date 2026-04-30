package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ultrasound-platform/internal/agent"
	"ultrasound-platform/internal/config"
	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/device"
	"ultrasound-platform/internal/report"
	"ultrasound-platform/internal/router"
	"ultrasound-platform/internal/storage"
	pb "ultrasound-platform/proto/pb"

	"google.golang.org/grpc"
)

func main() {
	log.Println("========================================")
	log.Println("  掌上超声智能诊断与设备管理平台")
	log.Println("  Handheld Ultrasound AI Platform")
	log.Println("========================================")

	// 加载配置
	cfg := config.Load()

	// 初始化数据库
	if err := database.Init(&cfg.Database); err != nil {
		log.Fatalf("Failed to init database: %v", err)
	}
	defer database.Close()

	// 初始化 MinIO 存储
	store, err := storage.NewMinIOClient(&cfg.MinIO)
	if err != nil {
		log.Printf("Warning: MinIO not available, using mock storage: %v", err)
		store = nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 初始化 DeviceAgent
	deviceAgent := device.NewDeviceAgent(store, cfg.Agent.MaxConcurrentTasks)
	deviceAgent.Start(ctx)
	defer deviceAgent.Stop()

	// 初始化 AI 调度器
	var diagClient agent.DiagnosisClient
	// 尝试连接 Python AI 服务
	grpcClient, err := agent.NewGRPCDiagnosisClient(cfg.GRPC.DiagnosisServicePort)
	if err != nil {
		log.Printf("Warning: Python AI service not available, using mock: %v", err)
	} else {
		diagClient = grpcClient
		defer grpcClient.Close()
	}

	scheduler := agent.NewScheduler(cfg.Agent.MaxConcurrentTasks, diagClient)
	scheduler.Start(ctx)
	defer scheduler.Stop()

	// 注册模拟 Agent 节点
	scheduler.RegisterAgent("agent-diagnosis-01", "DIAGNOSIS", "localhost", 5)
	scheduler.RegisterAgent("agent-diagnosis-02", "DIAGNOSIS", "localhost", 5)

	// 初始化报告生成器
	reportGen := report.NewGenerator(store)

	// 启动 gRPC 设备服务
	grpcServer := startGRPCServer(cfg, deviceAgent)
	defer grpcServer.GracefulStop()

	// 启动 HTTP API 服务
	r := router.Setup(deviceAgent, scheduler, reportGen)
	srv := &http.Server{
		Addr:    ":" + cfg.Server.Port,
		Handler: r,
	}

	go func() {
		log.Printf("[HTTP] API Server starting on port %s", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	// 优雅退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}
	log.Println("Server exited")
}

func startGRPCServer(cfg *config.Config, deviceAgent *device.DeviceAgent) *grpc.Server {
	lis, err := net.Listen("tcp", cfg.GRPC.DeviceServicePort)
	if err != nil {
		log.Fatalf("Failed to listen gRPC: %v", err)
	}

	s := grpc.NewServer(
		grpc.MaxRecvMsgSize(16<<20), // 16MB - 超声帧可能较大
		grpc.MaxSendMsgSize(16<<20),
	)
	deviceGRPC := device.NewGRPCServer(deviceAgent)
	pb.RegisterDeviceServiceServer(s, deviceGRPC)

	log.Printf("[gRPC] Device service starting on %s", cfg.GRPC.DeviceServicePort)
	go func() {
		if err := s.Serve(lis); err != nil {
			log.Fatalf("gRPC server failed: %v", err)
		}
	}()
	return s
}
