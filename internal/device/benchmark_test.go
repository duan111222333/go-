package device

import (
	"context"
	"testing"
	"time"
)

// BenchmarkReceiveFrame 测试帧接收吞吐量
func BenchmarkReceiveFrame(b *testing.B) {
	agent := &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		frameCh:       make(chan *FrameData, 10000),
		maxConcurrent: 10,
		stopCh:        make(chan struct{}),
	}

	// 启动消费者防止 channel 满
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-agent.frameCh:
				// drain
			}
		}
	}()

	frame := &FrameData{
		DeviceID:   "bench-dev-001",
		PatientID:  "bench-pat-001",
		SessionID:  "bench-session-001",
		FrameIndex: 0,
		Data:       make([]byte, 4096), // 4KB DICOM frame
		Format:     "DICOM",
		Timestamp:  time.Now(),
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		frame.FrameIndex = i
		_ = agent.ReceiveFrame(frame)
	}
}

// BenchmarkReceiveFrameParallel 并发帧接收 benchmark
func BenchmarkReceiveFrameParallel(b *testing.B) {
	agent := &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		frameCh:       make(chan *FrameData, 100000),
		maxConcurrent: 10,
		stopCh:        make(chan struct{}),
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for i := 0; i < 10; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-agent.frameCh:
				}
			}
		}()
	}

	b.ResetTimer()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		frame := &FrameData{
			DeviceID:  "bench-dev-001",
			SessionID: "bench-session-001",
			Data:      make([]byte, 4096),
			Format:    "DICOM",
			Timestamp: time.Now(),
		}
		i := 0
		for pb.Next() {
			frame.FrameIndex = i
			_ = agent.ReceiveFrame(frame)
			i++
		}
	})
}

// BenchmarkConcurrentDeviceRegistration 并发设备注册 benchmark (内存操作)
func BenchmarkConcurrentDeviceRegistration(b *testing.B) {
	agent := &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		frameCh:       make(chan *FrameData, 100),
		maxConcurrent: 5,
		stopCh:        make(chan struct{}),
	}

	b.ResetTimer()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			agent.mu.Lock()
			agent.devices["dev-bench-"+string(rune(i))] = &DeviceConnection{
				DeviceID:      "dev-bench",
				Status:        "ONLINE",
				LastHeartbeat: time.Now(),
			}
			agent.mu.Unlock()
			i++
		}
	})
}
