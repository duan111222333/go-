package handler

import (
	"net/http"
	"strings"

	"ultrasound-platform/internal/agent"
	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/model"

	"github.com/gin-gonic/gin"
)

// DiagnosisHandler 诊断任务 REST API
type DiagnosisHandler struct {
	scheduler *agent.Scheduler
}

func NewDiagnosisHandler(scheduler *agent.Scheduler) *DiagnosisHandler {
	return &DiagnosisHandler{scheduler: scheduler}
}

// SubmitDiagnosis 提交诊断任务
func (h *DiagnosisHandler) SubmitDiagnosis(c *gin.Context) {
	var req struct {
		SessionID   string `json:"session_id" binding:"required"`
		PatientID   string `json:"patient_id"`
		ModelType   string `json:"model_type" binding:"required,oneof=NODULE_DETECTION FETAL_HEART SEGMENTATION"`
		ImagePath   string `json:"image_path"`
		Priority    int    `json:"priority"`
		LLMProvider string `json:"llm_provider"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Priority == 0 {
		req.Priority = 5
	}

	provider := strings.ToUpper(strings.TrimSpace(req.LLMProvider))
	if provider == "" {
		provider = "NONE"
	}
	if provider != "NONE" && provider != "QWEN" && provider != "DEEPSEEK" && provider != "DOUBAO" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "llm_provider must be one of NONE/QWEN/DEEPSEEK/DOUBAO"})
		return
	}

	if req.PatientID == "" || req.ImagePath == "" {
		var session model.UltrasoundSession
		if err := database.DB.First(&session, "id = ?", req.SessionID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "session not found, provide valid session_id"})
			return
		}

		if req.PatientID == "" {
			req.PatientID = session.PatientID
		}
		if req.ImagePath == "" {
			req.ImagePath = session.ImagePath
		}
	}

	if req.ImagePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image_path is required or upload dicom to session first"})
		return
	}

	task, err := h.scheduler.SubmitTask(req.SessionID, req.PatientID, req.ModelType, req.ImagePath, req.Priority, provider)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"task_id":      task.ID,
		"status":       task.Status,
		"llm_provider": task.LLMProvider,
		"message":      "diagnosis task submitted",
	})
}

// GetDiagnosisResult 查询诊断结果
func (h *DiagnosisHandler) GetDiagnosisResult(c *gin.Context) {
	taskID := c.Param("task_id")
	var task model.DiagnosisTask
	if err := database.DB.First(&task, "id = ?", taskID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	c.JSON(http.StatusOK, task)
}

// ListDiagnosisTasks 诊断任务列表
func (h *DiagnosisHandler) ListDiagnosisTasks(c *gin.Context) {
	var tasks []model.DiagnosisTask
	query := database.DB.Order("submitted_at DESC")

	if patientID := c.Query("patient_id"); patientID != "" {
		query = query.Where("patient_id = ?", patientID)
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if modelType := c.Query("model_type"); modelType != "" {
		query = query.Where("model_type = ?", modelType)
	}

	query.Limit(50).Find(&tasks)
	c.JSON(http.StatusOK, gin.H{"data": tasks})
}

// GetSchedulerStats 获取调度器状态
func (h *DiagnosisHandler) GetSchedulerStats(c *gin.Context) {
	stats := h.scheduler.GetStats()
	c.JSON(http.StatusOK, stats)
}
