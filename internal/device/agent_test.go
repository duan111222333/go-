package device

import (
	"testing"
	"time"
)

func TestDeviceAgent_RegisterAndConnect(t *testing.T) {
	// 注意：此测试需要 database.DB 已初始化
	// 这里测试内存中的设备管理逻辑
	agent := &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		frameCh:       make(chan *FrameData, 100),
		maxConcurrent: 5,
		stopCh:        make(chan struct{}),
	}

	// 测试设备连接
	conn := &DeviceConnection{
		DeviceID:      "test-device-001",
		Status:        "ONLINE",
		LastHeartbeat: time.Now(),
	}
	agent.devices["test-device-001"] = conn

	// 测试获取状态
	status, err := agent.GetDeviceStatus("test-device-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status.Status != "ONLINE" {
		t.Errorf("expected ONLINE, got %s", status.Status)
	}

	// 测试不存在的设备
	_, err = agent.GetDeviceStatus("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent device")
	}
}

func TestDeviceAgent_ReceiveFrame(t *testing.T) {
	agent := &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		frameCh:       make(chan *FrameData, 10),
		maxConcurrent: 5,
		stopCh:        make(chan struct{}),
	}

	frame := &FrameData{
		DeviceID:   "dev-001",
		SessionID:  "session-001",
		FrameIndex: 0,
		Data:       []byte("test frame data"),
		Format:     "DICOM",
		Timestamp:  time.Now(),
	}

	err := agent.ReceiveFrame(frame)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 验证 channel 中有数据
	select {
	case received := <-agent.frameCh:
		if received.DeviceID != "dev-001" {
			t.Errorf("expected dev-001, got %s", received.DeviceID)
		}
	default:
		t.Error("expected frame in channel")
	}
}

func TestDeviceAgent_FrameBufferFull(t *testing.T) {
	agent := &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		frameCh:       make(chan *FrameData, 1), // 容量为1
		maxConcurrent: 1,
		stopCh:        make(chan struct{}),
	}

	// 第一帧应成功
	frame1 := &FrameData{DeviceID: "dev-001", FrameIndex: 0, Data: []byte("f1")}
	if err := agent.ReceiveFrame(frame1); err != nil {
		t.Fatalf("first frame should succeed: %v", err)
	}

	// 第二帧应失败（缓冲区满）
	frame2 := &FrameData{DeviceID: "dev-001", FrameIndex: 1, Data: []byte("f2")}
	if err := agent.ReceiveFrame(frame2); err == nil {
		t.Error("expected error for full buffer")
	}
}

func TestDeviceAgent_Heartbeat(t *testing.T) {
	agent := &DeviceAgent{
		devices: make(map[string]*DeviceConnection),
		frameCh: make(chan *FrameData, 10),
		stopCh:  make(chan struct{}),
	}

	agent.devices["dev-001"] = &DeviceConnection{
		DeviceID:      "dev-001",
		Status:        "ERROR",
		LastHeartbeat: time.Now().Add(-time.Minute),
	}

	agent.UpdateHeartbeat("dev-001")

	conn := agent.devices["dev-001"]
	if conn.Status != "ONLINE" {
		t.Errorf("expected ONLINE after heartbeat, got %s", conn.Status)
	}
	if time.Since(conn.LastHeartbeat) > time.Second {
		t.Error("heartbeat time not updated")
	}
}

func TestDeviceAgent_GetAllDevices(t *testing.T) {
	agent := &DeviceAgent{
		devices: make(map[string]*DeviceConnection),
		frameCh: make(chan *FrameData, 10),
		stopCh:  make(chan struct{}),
	}

	agent.devices["dev-001"] = &DeviceConnection{DeviceID: "dev-001", Status: "ONLINE"}
	agent.devices["dev-002"] = &DeviceConnection{DeviceID: "dev-002", Status: "OFFLINE"}

	devices := agent.GetAllDevices()
	if len(devices) != 2 {
		t.Errorf("expected 2 devices, got %d", len(devices))
	}
}
