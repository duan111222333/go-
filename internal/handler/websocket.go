package handler

import (
	"log"
	"net/http"
	"sync"
	"time"

	"ultrasound-platform/internal/device"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// WebSocketHandler 实时影像流 & 设备状态推送
type WebSocketHandler struct {
	agent       *device.DeviceAgent
	mu          sync.RWMutex
	subscribers map[string]map[*websocket.Conn]struct{} // deviceID -> connections
}

func NewWebSocketHandler(agent *device.DeviceAgent) *WebSocketHandler {
	return &WebSocketHandler{
		agent:       agent,
		subscribers: make(map[string]map[*websocket.Conn]struct{}),
	}
}

// StreamDeviceStatus WebSocket - 实时推送设备状态
func (h *WebSocketHandler) StreamDeviceStatus(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[WebSocket] Upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// 定时推送所有设备状态
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			devices := h.agent.GetAllDevices()
			statusList := make([]map[string]interface{}, 0, len(devices))
			for _, d := range devices {
				statusList = append(statusList, map[string]interface{}{
					"device_id":      d.DeviceID,
					"status":         d.Status,
					"session_id":     d.SessionID,
					"frame_count":    d.FrameCount,
					"last_heartbeat": d.LastHeartbeat,
				})
			}
			if err := conn.WriteJSON(map[string]interface{}{
				"type":      "device_status",
				"timestamp": time.Now(),
				"devices":   statusList,
			}); err != nil {
				return
			}
		}
	}
}

// StreamDiagnosisUpdates WebSocket - 实时推送诊断任务进度
func (h *WebSocketHandler) StreamDiagnosisUpdates(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[WebSocket] Upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := conn.WriteJSON(map[string]interface{}{
				"type":      "heartbeat",
				"timestamp": time.Now(),
			}); err != nil {
				return
			}
		}
	}
}
