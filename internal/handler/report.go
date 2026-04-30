package handler

import (
	"net/http"

	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/model"
	"ultrasound-platform/internal/report"

	"github.com/gin-gonic/gin"
)

// ReportHandler 诊断报告 REST API
type ReportHandler struct {
	generator *report.Generator
}

func NewReportHandler(generator *report.Generator) *ReportHandler {
	return &ReportHandler{generator: generator}
}

// GenerateReport 生成诊断报告
func (h *ReportHandler) GenerateReport(c *gin.Context) {
	var req struct {
		TaskID    string `json:"task_id" binding:"required"`
		PatientID string `json:"patient_id" binding:"required"`
		DoctorID  string `json:"doctor_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	rpt, err := h.generator.Generate(req.TaskID, req.PatientID, req.DoctorID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, rpt)
}

// GetReport 获取报告详情
func (h *ReportHandler) GetReport(c *gin.Context) {
	id := c.Param("id")
	var rpt model.DiagnosisReport
	if err := database.DB.First(&rpt, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}
	c.JSON(http.StatusOK, rpt)
}

// ListReports 报告列表
func (h *ReportHandler) ListReports(c *gin.Context) {
	var reports []model.DiagnosisReport
	query := database.DB.Order("created_at DESC")

	if patientID := c.Query("patient_id"); patientID != "" {
		query = query.Where("patient_id = ?", patientID)
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	query.Limit(50).Find(&reports)
	c.JSON(http.StatusOK, gin.H{"data": reports})
}

// ReviewReport 审核报告
func (h *ReportHandler) ReviewReport(c *gin.Context) {
	id := c.Param("id")
	var rpt model.DiagnosisReport
	if err := database.DB.First(&rpt, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}

	database.DB.Model(&rpt).Update("status", "REVIEWED")
	c.JSON(http.StatusOK, gin.H{"message": "report reviewed"})
}

// PublishReport 发布报告
func (h *ReportHandler) PublishReport(c *gin.Context) {
	id := c.Param("id")
	var rpt model.DiagnosisReport
	if err := database.DB.First(&rpt, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}

	if rpt.Status != "REVIEWED" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "report must be reviewed before publishing"})
		return
	}

	database.DB.Model(&rpt).Update("status", "PUBLISHED")
	c.JSON(http.StatusOK, gin.H{"message": "report published"})
}
