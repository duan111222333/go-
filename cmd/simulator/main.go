package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"ultrasound-platform/internal/config"
	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/device"
	"ultrasound-platform/internal/storage"
)

// 设备模拟器入口 - 模拟多台掌上超声设备并发接入
func main() {
	log.Println("========================================")
	log.Println("  设备模拟器 - Device Simulator")
	log.Println("========================================")

	cfg := config.Load()

	if err := database.Init(&cfg.Database); err != nil {
		log.Fatalf("Failed to init database: %v", err)
	}
	defer database.Close()

	store, err := storage.NewMinIOClient(&cfg.MinIO)
	if err != nil {
		log.Printf("Warning: MinIO not available: %v", err)
		store = nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	deviceAgent := device.NewDeviceAgent(store, cfg.Agent.MaxConcurrentTasks)
	deviceAgent.Start(ctx)
	defer deviceAgent.Stop()

	// 设备数量
	deviceCount := 10
	if v := os.Getenv("DEVICE_COUNT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			deviceCount = n
		}
	}

	sim := device.NewSimulator(deviceAgent, deviceCount)

	// 在 goroutine 中运行模拟
	done := make(chan struct{})
	go func() {
		sim.RunSimulation(ctx)
		close(done)
	}()

	// 等待完成或中断
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-done:
		log.Println("Simulation completed")
	case <-quit:
		cancel()
		log.Println("Simulation interrupted")
	}
}
