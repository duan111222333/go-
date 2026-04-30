package model

import (
	"time"

	"gorm.io/gorm"
)

// Device 超声设备模型
type Device struct {
	ID              string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Name            string         `gorm:"type:varchar(128);not null" json:"name"`
	DeviceType      string         `gorm:"type:varchar(32);not null" json:"device_type"` // HANDHELD / CART
	SerialNumber    string         `gorm:"type:varchar(64);uniqueIndex" json:"serial_number"`
	FirmwareVersion string         `gorm:"type:varchar(32)" json:"firmware_version"`
	Status          string         `gorm:"type:varchar(16);default:OFFLINE" json:"status"` // ONLINE / OFFLINE / ERROR
	LastHeartbeat   *time.Time     `json:"last_heartbeat"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

// Patient 患者模型
type Patient struct {
	ID        string         `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Name      string         `gorm:"type:varchar(64);not null" json:"name"`
	Gender    string         `gorm:"type:varchar(8)" json:"gender"` // M / F
	Age       int            `gorm:"type:int" json:"age"`
	Phone     string         `gorm:"type:varchar(20)" json:"phone"`
	IDCard    string         `gorm:"type:varchar(20);index" json:"id_card"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// UltrasoundSession 超声检查会话
type UltrasoundSession struct {
	ID         string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	DeviceID   string     `gorm:"type:varchar(36);index" json:"device_id"`
	PatientID  string     `gorm:"type:varchar(36);index" json:"patient_id"`
	DoctorID   string     `gorm:"type:varchar(36)" json:"doctor_id"`
	Status     string     `gorm:"type:varchar(16);default:ACTIVE" json:"status"` // ACTIVE / COMPLETED / CANCELLED
	StartTime  time.Time  `json:"start_time"`
	EndTime    *time.Time `json:"end_time"`
	FrameCount int        `gorm:"default:0" json:"frame_count"`
	ImagePath  string     `gorm:"type:varchar(256)" json:"image_path"` // MinIO 路径
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`

	Device  Device  `gorm:"foreignKey:DeviceID" json:"device,omitempty"`
	Patient Patient `gorm:"foreignKey:PatientID" json:"patient,omitempty"`
}

// DiagnosisTask AI 诊断任务
type DiagnosisTask struct {
	ID          string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	SessionID   string     `gorm:"type:varchar(36);index" json:"session_id"`
	PatientID   string     `gorm:"type:varchar(36);index" json:"patient_id"`
	ModelType   string     `gorm:"type:varchar(32);not null" json:"model_type"`       // NODULE_DETECTION / FETAL_HEART / SEGMENTATION
	LLMProvider string     `gorm:"type:varchar(16);default:NONE" json:"llm_provider"` // NONE / QWEN / DEEPSEEK / DOUBAO
	Status      string     `gorm:"type:varchar(16);default:PENDING" json:"status"`    // PENDING / PROCESSING / COMPLETED / FAILED
	Priority    int        `gorm:"default:5" json:"priority"`
	ImagePath   string     `gorm:"type:varchar(256)" json:"image_path"`
	ResultJSON  string     `gorm:"type:text" json:"result_json"`
	Confidence  float64    `gorm:"type:decimal(5,4)" json:"confidence"`
	AgentID     string     `gorm:"type:varchar(36)" json:"agent_id"`
	SubmittedAt time.Time  `json:"submitted_at"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// DiagnosisReport 诊断报告
type DiagnosisReport struct {
	ID             string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	TaskID         string    `gorm:"type:varchar(36);index" json:"task_id"`
	PatientID      string    `gorm:"type:varchar(36);index" json:"patient_id"`
	DoctorID       string    `gorm:"type:varchar(36)" json:"doctor_id"`
	ReportPath     string    `gorm:"type:varchar(256)" json:"report_path"` // PDF 路径
	Summary        string    `gorm:"type:text" json:"summary"`
	Findings       string    `gorm:"type:text" json:"findings"`
	Recommendation string    `gorm:"type:text" json:"recommendation"`
	Status         string    `gorm:"type:varchar(16);default:DRAFT" json:"status"` // DRAFT / REVIEWED / PUBLISHED
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// AgentInfo Agent 注册信息
type AgentInfo struct {
	ID            string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	AgentType     string     `gorm:"type:varchar(32);not null" json:"agent_type"` // DEVICE / DIAGNOSIS / REPORT
	Hostname      string     `gorm:"type:varchar(128)" json:"hostname"`
	Status        string     `gorm:"type:varchar(16);default:IDLE" json:"status"` // IDLE / BUSY / OFFLINE
	CPUUsage      float64    `gorm:"type:decimal(5,2)" json:"cpu_usage"`
	MemoryUsage   float64    `gorm:"type:decimal(5,2)" json:"memory_usage"`
	ActiveTasks   int        `gorm:"default:0" json:"active_tasks"`
	MaxTasks      int        `gorm:"default:10" json:"max_tasks"`
	LastHeartbeat *time.Time `json:"last_heartbeat"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}
