package device

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Simulator 设备模拟器 - 模拟多设备并发接入
type Simulator struct {
	agent       *DeviceAgent
	deviceCount int
}

func NewSimulator(agent *DeviceAgent, deviceCount int) *Simulator {
	return &Simulator{
		agent:       agent,
		deviceCount: deviceCount,
	}
}

// RunSimulation 运行模拟 - 并发模拟多台掌上超声设备
func (s *Simulator) RunSimulation(ctx context.Context) {
	log.Printf("[Simulator] Starting simulation with %d devices", s.deviceCount)

	var wg sync.WaitGroup

	for i := 0; i < s.deviceCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			s.simulateDevice(ctx, idx)
		}(i)
	}

	wg.Wait()
	log.Println("[Simulator] Simulation completed")
}

func (s *Simulator) simulateDevice(ctx context.Context, idx int) {
	deviceName := fmt.Sprintf("Handheld-US-%03d", idx+1)
	serialNumber := fmt.Sprintf("SN-%s", uuid.New().String()[:8])

	// 注册设备
	deviceID, err := s.agent.RegisterDevice(deviceName, "HANDHELD", serialNumber, "v2.1.0")
	if err != nil {
		log.Printf("[Simulator] Failed to register device %s: %v", deviceName, err)
		return
	}

	// 设备上线
	if err := s.agent.ConnectDevice(deviceID); err != nil {
		log.Printf("[Simulator] Failed to connect device %s: %v", deviceID, err)
		return
	}

	// 开始采集会话
	patientID := uuid.New().String()
	sessionID, err := s.agent.StartSession(deviceID, patientID, "doctor-001")
	if err != nil {
		log.Printf("[Simulator] Failed to start session on device %s: %v", deviceID, err)
		return
	}

	// 模拟帧数据流
	frameCount := 50 + rand.Intn(100) // 50-150 帧
	for i := 0; i < frameCount; i++ {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// 生成模拟 DICOM 帧数据 (1KB-10KB)
		frameSize := 1024 + rand.Intn(9216)
		frameData := make([]byte, frameSize)
		rand.Read(frameData)

		frame := &FrameData{
			DeviceID:   deviceID,
			PatientID:  patientID,
			SessionID:  sessionID,
			FrameIndex: i,
			Data:       frameData,
			Format:     "DICOM",
			Timestamp:  time.Now(),
		}

		if err := s.agent.ReceiveFrame(frame); err != nil {
			log.Printf("[Simulator] Device %s frame %d dropped: %v", deviceName, i, err)
		}

		// 模拟采集间隔 (~30fps)
		time.Sleep(33 * time.Millisecond)
	}

	// 更新心跳
	s.agent.UpdateHeartbeat(deviceID)
	log.Printf("[Simulator] Device %s completed: %d frames sent", deviceName, frameCount)
}
