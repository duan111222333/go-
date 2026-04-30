package handler

import (
	"io"
	"net/http"
	"time"

	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/device"
	"ultrasound-platform/internal/model"

	"github.com/gin-gonic/gin"
)

// DeviceHandler 设备管理 REST API
type DeviceHandler struct {
	agent *device.DeviceAgent
}

func NewDeviceHandler(agent *device.DeviceAgent) *DeviceHandler {
	return &DeviceHandler{agent: agent}
}

// RegisterDevice 注册设备
func (h *DeviceHandler) RegisterDevice(c *gin.Context) {
	var req struct {
		Name            string `json:"name" binding:"required"`
		DeviceType      string `json:"device_type" binding:"required,oneof=HANDHELD CART"`
		SerialNumber    string `json:"serial_number" binding:"required"`
		FirmwareVersion string `json:"firmware_version"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deviceID, err := h.agent.RegisterDevice(req.Name, req.DeviceType, req.SerialNumber, req.FirmwareVersion)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"device_id": deviceID,
		"message":   "device registered successfully",
	})
}

// ConnectDevice 设备上线
func (h *DeviceHandler) ConnectDevice(c *gin.Context) {
	deviceID := c.Param("id")
	if err := h.agent.ConnectDevice(deviceID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"device_id": deviceID,
		"status":    "ONLINE",
		"message":   "device connected successfully",
	})
}

// GetDeviceStatus 获取设备状态
func (h *DeviceHandler) GetDeviceStatus(c *gin.Context) {
	id := c.Param("id")
	conn, err := h.agent.GetDeviceStatus(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"device_id":      conn.DeviceID,
		"status":         conn.Status,
		"session_id":     conn.SessionID,
		"frame_count":    conn.FrameCount,
		"last_heartbeat": conn.LastHeartbeat,
	})
}

// ListDevices 设备列表
func (h *DeviceHandler) ListDevices(c *gin.Context) {
	var devices []model.Device
	database.DB.Order("created_at DESC").Find(&devices)
	c.JSON(http.StatusOK, gin.H{"data": devices})
}

// StartSession 开始采集会话
func (h *DeviceHandler) StartSession(c *gin.Context) {
	deviceID := c.Param("id")
	var req struct {
		PatientID string `json:"patient_id" binding:"required"`
		DoctorID  string `json:"doctor_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	sessionID, err := h.agent.StartSession(deviceID, req.PatientID, req.DoctorID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"session_id": sessionID,
		"message":    "session started",
	})
}

// UploadSessionDICOM 上传会话 DICOM 文件
func (h *DeviceHandler) UploadSessionDICOM(c *gin.Context) {
	sessionID := c.Param("session_id")

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing form file: file"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to open uploaded file"})
		return
	}
	defer file.Close()

	const maxUploadSize = 64 << 20 // 64MB
	data, err := io.ReadAll(io.LimitReader(file, maxUploadSize+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded file"})
		return
	}
	if len(data) > maxUploadSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file too large, max 64MB"})
		return
	}

	imagePath, err := h.agent.UploadSessionDICOM(c.Request.Context(), sessionID, fileHeader.Filename, data)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"session_id": sessionID,
		"image_path": imagePath,
		"size":      len(data),
		"message":   "dicom uploaded successfully",
	})
}

// ListSessions 获取检查会话列表
func (h *DeviceHandler) ListSessions(c *gin.Context) {
	var sessions []model.UltrasoundSession
	query := database.DB.Preload("Device").Preload("Patient").Order("created_at DESC")

	if deviceID := c.Query("device_id"); deviceID != "" {
		query = query.Where("device_id = ?", deviceID)
	}
	if patientID := c.Query("patient_id"); patientID != "" {
		query = query.Where("patient_id = ?", patientID)
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	query.Limit(50).Find(&sessions)
	c.JSON(http.StatusOK, gin.H{"data": sessions})
}

// EndSession 结束采集会话
func (h *DeviceHandler) EndSession(c *gin.Context) {
	sessionID := c.Param("session_id")
	now := time.Now()
	if err := database.DB.Model(&model.UltrasoundSession{}).
		Where("id = ?", sessionID).
		Updates(map[string]interface{}{
			"status":   "COMPLETED",
			"end_time": &now,
		}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to end session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "session ended"})
}
