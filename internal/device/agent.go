package device

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/model"
	"ultrasound-platform/internal/storage"

	"github.com/google/uuid"
)

// DeviceAgent 设备管理 Agent - 监控设备状态，管理数据采集
type DeviceAgent struct {
	mu            sync.RWMutex
	devices       map[string]*DeviceConnection
	storage       *storage.MinIOClient
	frameCh       chan *FrameData
	maxConcurrent int
	stopCh        chan struct{}
}

// DeviceConnection 设备连接信息
type DeviceConnection struct {
	DeviceID      string
	Status        string // ONLINE / OFFLINE / ERROR
	SessionID     string
	FrameCount    int
	LastHeartbeat time.Time
	cancelFunc    context.CancelFunc
}

// FrameData 帧数据
type FrameData struct {
	DeviceID   string
	PatientID  string
	SessionID  string
	FrameIndex int
	Data       []byte
	Format     string
	Timestamp  time.Time
}

func NewDeviceAgent(store *storage.MinIOClient, maxConcurrent int) *DeviceAgent {
	return &DeviceAgent{
		devices:       make(map[string]*DeviceConnection),
		storage:       store,
		frameCh:       make(chan *FrameData, 1000), // 缓冲 channel
		maxConcurrent: maxConcurrent,
		stopCh:        make(chan struct{}),
	}
}

// Start 启动 DeviceAgent
func (da *DeviceAgent) Start(ctx context.Context) {
	log.Println("[DeviceAgent] Starting...")

	// 启动帧处理 worker 池
	for i := 0; i < da.maxConcurrent; i++ {
		go da.frameWorker(ctx, i)
	}

	// 启动设备健康检查
	go da.healthChecker(ctx)

	log.Println("[DeviceAgent] Started with", da.maxConcurrent, "workers")
}

// RegisterDevice 注册设备
func (da *DeviceAgent) RegisterDevice(name, deviceType, serialNumber, firmwareVersion string) (string, error) {
	deviceID := uuid.New().String()

	device := &model.Device{
		ID:              deviceID,
		Name:            name,
		DeviceType:      deviceType,
		SerialNumber:    serialNumber,
		FirmwareVersion: firmwareVersion,
		Status:          "OFFLINE",
	}

	if err := database.DB.Create(device).Error; err != nil {
		return "", fmt.Errorf("failed to register device: %w", err)
	}

	da.mu.Lock()
	da.devices[deviceID] = &DeviceConnection{
		DeviceID:      deviceID,
		Status:        "OFFLINE",
		LastHeartbeat: time.Now(),
	}
	da.mu.Unlock()

	log.Printf("[DeviceAgent] Device registered: %s (%s)", name, deviceID)
	return deviceID, nil
}

// ConnectDevice 设备上线
func (da *DeviceAgent) ConnectDevice(deviceID string) error {
	da.mu.Lock()
	defer da.mu.Unlock()

	conn, exists := da.devices[deviceID]
	if !exists {
		conn = &DeviceConnection{DeviceID: deviceID}
		da.devices[deviceID] = conn
	}

	conn.Status = "ONLINE"
	conn.LastHeartbeat = time.Now()

	database.DB.Model(&model.Device{}).Where("id = ?", deviceID).Updates(map[string]interface{}{
		"status":         "ONLINE",
		"last_heartbeat": time.Now(),
	})

	log.Printf("[DeviceAgent] Device connected: %s", deviceID)
	return nil
}

// StartSession 开始采集会话
func (da *DeviceAgent) StartSession(deviceID, patientID, doctorID string) (string, error) {
	da.mu.RLock()
	conn, exists := da.devices[deviceID]
	da.mu.RUnlock()

	if !exists || conn.Status != "ONLINE" {
		return "", fmt.Errorf("device %s is not online", deviceID)
	}

	sessionID := uuid.New().String()
	session := &model.UltrasoundSession{
		ID:        sessionID,
		DeviceID:  deviceID,
		PatientID: patientID,
		DoctorID:  doctorID,
		Status:    "ACTIVE",
		StartTime: time.Now(),
	}

	if err := database.DB.Create(session).Error; err != nil {
		return "", fmt.Errorf("failed to create session: %w", err)
	}

	da.mu.Lock()
	conn.SessionID = sessionID
	conn.FrameCount = 0
	da.mu.Unlock()

	log.Printf("[DeviceAgent] Session started: %s on device %s", sessionID, deviceID)
	return sessionID, nil
}

// UploadSessionDICOM 上传 DICOM 文件并关联到会话
func (da *DeviceAgent) UploadSessionDICOM(ctx context.Context, sessionID, fileName string, data []byte) (string, error) {
	if da.storage == nil {
		return "", fmt.Errorf("minio storage is not available")
	}

	var session model.UltrasoundSession
	if err := database.DB.First(&session, "id = ?", sessionID).Error; err != nil {
		return "", fmt.Errorf("session not found: %w", err)
	}

	safeName := filepath.Base(strings.TrimSpace(fileName))
	if safeName == "" || safeName == "." {
		safeName = "upload.dcm"
	}

	objectName := fmt.Sprintf("sessions/%s/dicom/%d_%s", sessionID, time.Now().UnixNano(), safeName)
	storedPath, err := da.storage.UploadImage(ctx, objectName, data, "application/dicom")
	if err != nil {
		return "", err
	}

	session.ImagePath = storedPath
	session.FrameCount++
	if err := database.DB.Save(&session).Error; err != nil {
		return "", fmt.Errorf("failed to update session with dicom path: %w", err)
	}

	return storedPath, nil
}

// ReceiveFrame 接收影像帧 - 通过 channel 异步处理
func (da *DeviceAgent) ReceiveFrame(frame *FrameData) error {
	select {
	case da.frameCh <- frame:
		return nil
	default:
		return fmt.Errorf("frame buffer full, dropping frame %d from device %s", frame.FrameIndex, frame.DeviceID)
	}
}

// frameWorker 帧处理 worker
func (da *DeviceAgent) frameWorker(ctx context.Context, workerID int) {
	log.Printf("[DeviceAgent] Frame worker %d started", workerID)
	for {
		select {
		case <-ctx.Done():
			return
		case <-da.stopCh:
			return
		case frame := <-da.frameCh:
			da.processFrame(ctx, frame)
		}
	}
}

// processFrame 处理单帧 - 存储到 MinIO
func (da *DeviceAgent) processFrame(ctx context.Context, frame *FrameData) {
	if da.storage == nil {
		// MinIO 不可用时仅更新计数
		da.mu.Lock()
		if conn, ok := da.devices[frame.DeviceID]; ok {
			conn.FrameCount++
		}
		da.mu.Unlock()
		database.DB.Model(&model.UltrasoundSession{}).
			Where("id = ?", frame.SessionID).
			Update("frame_count", frame.FrameIndex+1)
		return
	}

	objectName := fmt.Sprintf("sessions/%s/frame_%05d.dcm", frame.SessionID, frame.FrameIndex)
	contentType := "application/dicom"
	if frame.Format == "RAW" {
		contentType = "application/octet-stream"
	}

	if _, err := da.storage.UploadImage(ctx, objectName, frame.Data, contentType); err != nil {
		log.Printf("[DeviceAgent] Failed to store frame %d: %v", frame.FrameIndex, err)
		return
	}

	// 更新会话帧计数
	da.mu.Lock()
	if conn, ok := da.devices[frame.DeviceID]; ok {
		conn.FrameCount++
	}
	da.mu.Unlock()

	database.DB.Model(&model.UltrasoundSession{}).
		Where("id = ?", frame.SessionID).
		Update("frame_count", frame.FrameIndex+1)
}

// healthChecker 设备健康检查 - 定时巡检
func (da *DeviceAgent) healthChecker(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-da.stopCh:
			return
		case <-ticker.C:
			da.checkDeviceHealth()
		}
	}
}

func (da *DeviceAgent) checkDeviceHealth() {
	da.mu.RLock()
	defer da.mu.RUnlock()

	timeout := 30 * time.Second
	for id, conn := range da.devices {
		if conn.Status == "ONLINE" && time.Since(conn.LastHeartbeat) > timeout {
			log.Printf("[DeviceAgent] Device %s heartbeat timeout, marking as ERROR", id)
			conn.Status = "ERROR"
			database.DB.Model(&model.Device{}).Where("id = ?", id).Update("status", "ERROR")
		}
	}
}

// UpdateHeartbeat 更新设备心跳
func (da *DeviceAgent) UpdateHeartbeat(deviceID string) {
	da.mu.Lock()
	defer da.mu.Unlock()

	if conn, ok := da.devices[deviceID]; ok {
		conn.LastHeartbeat = time.Now()
		if conn.Status == "ERROR" {
			conn.Status = "ONLINE"
			log.Printf("[DeviceAgent] Device %s recovered", deviceID)
		}
	}

	if database.DB != nil {
		now := time.Now()
		database.DB.Model(&model.Device{}).Where("id = ?", deviceID).Updates(map[string]interface{}{
			"status":         "ONLINE",
			"last_heartbeat": &now,
		})
	}
}

// GetDeviceStatus 获取设备状态
func (da *DeviceAgent) GetDeviceStatus(deviceID string) (*DeviceConnection, error) {
	da.mu.RLock()
	defer da.mu.RUnlock()

	conn, exists := da.devices[deviceID]
	if !exists {
		return nil, fmt.Errorf("device %s not found", deviceID)
	}
	return conn, nil
}

// GetAllDevices 获取所有设备状态
func (da *DeviceAgent) GetAllDevices() []*DeviceConnection {
	da.mu.RLock()
	defer da.mu.RUnlock()

	devices := make([]*DeviceConnection, 0, len(da.devices))
	for _, conn := range da.devices {
		devices = append(devices, conn)
	}
	return devices
}

// Stop 停止 DeviceAgent
func (da *DeviceAgent) Stop() {
	close(da.stopCh)
	log.Println("[DeviceAgent] Stopped")
}
