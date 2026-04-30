package handler

import (
	"net/http"

	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// PatientHandler 患者信息 CRUD
type PatientHandler struct{}

func NewPatientHandler() *PatientHandler {
	return &PatientHandler{}
}

// CreatePatient 创建患者
func (h *PatientHandler) CreatePatient(c *gin.Context) {
	var req struct {
		Name   string `json:"name" binding:"required"`
		Gender string `json:"gender" binding:"required,oneof=M F"`
		Age    int    `json:"age" binding:"required,min=0,max=150"`
		Phone  string `json:"phone"`
		IDCard string `json:"id_card"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	patient := &model.Patient{
		ID:     uuid.New().String(),
		Name:   req.Name,
		Gender: req.Gender,
		Age:    req.Age,
		Phone:  req.Phone,
		IDCard: req.IDCard,
	}

	if err := database.DB.Create(patient).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create patient"})
		return
	}

	c.JSON(http.StatusCreated, patient)
}

// GetPatient 获取患者信息
func (h *PatientHandler) GetPatient(c *gin.Context) {
	id := c.Param("id")
	var patient model.Patient
	if err := database.DB.First(&patient, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "patient not found"})
		return
	}
	c.JSON(http.StatusOK, patient)
}

// ListPatients 患者列表
func (h *PatientHandler) ListPatients(c *gin.Context) {
	var patients []model.Patient
	query := database.DB.Order("created_at DESC")

	// 支持姓名搜索
	if name := c.Query("name"); name != "" {
		query = query.Where("name LIKE ?", "%"+name+"%")
	}

	// 分页
	page := 1
	pageSize := 20
	query.Offset((page - 1) * pageSize).Limit(pageSize).Find(&patients)

	c.JSON(http.StatusOK, gin.H{
		"data":  patients,
		"total": len(patients),
	})
}

// UpdatePatient 更新患者
func (h *PatientHandler) UpdatePatient(c *gin.Context) {
	id := c.Param("id")
	var patient model.Patient
	if err := database.DB.First(&patient, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "patient not found"})
		return
	}

	var req struct {
		Name   string `json:"name"`
		Gender string `json:"gender"`
		Age    int    `json:"age"`
		Phone  string `json:"phone"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]interface{}{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Gender != "" {
		updates["gender"] = req.Gender
	}
	if req.Age > 0 {
		updates["age"] = req.Age
	}
	if req.Phone != "" {
		updates["phone"] = req.Phone
	}

	database.DB.Model(&patient).Updates(updates)
	c.JSON(http.StatusOK, patient)
}

// DeletePatient 删除患者
func (h *PatientHandler) DeletePatient(c *gin.Context) {
	id := c.Param("id")
	if err := database.DB.Delete(&model.Patient{}, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete patient"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "patient deleted"})
}
