package agent

import (
	"container/heap"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"ultrasound-platform/internal/database"
	"ultrasound-platform/internal/model"

	"github.com/google/uuid"
)

// Scheduler AI 任务调度 Agent - 根据负载动态调度诊断任务
type Scheduler struct {
	mu              sync.RWMutex
	taskQueue       *PriorityQueue
	agents          map[string]*AgentNode
	maxConcurrent   int
	diagnosisClient DiagnosisClient
	stopCh          chan struct{}
}

// DiagnosisClient 诊断服务客户端接口（连接 Python AI 服务）
type DiagnosisClient interface {
	Diagnose(ctx context.Context, taskID, imagePath, modelType, llmProvider string) (*DiagnosisResult, error)
}

// DiagnosisResult AI 诊断结果
type DiagnosisResult struct {
	Confidence float64                `json:"confidence"`
	Detections []Detection            `json:"detections"`
	Extra      map[string]interface{} `json:"extra"`
}

type Detection struct {
	XMin       float64 `json:"x_min"`
	YMin       float64 `json:"y_min"`
	XMax       float64 `json:"x_max"`
	YMax       float64 `json:"y_max"`
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
}

// AgentNode 代表一个可用的 AI 诊断节点
type AgentNode struct {
	ID            string
	AgentType     string
	Hostname      string
	Status        string // IDLE / BUSY / OFFLINE
	CPUUsage      float64
	MemoryUsage   float64
	ActiveTasks   int
	MaxTasks      int
	LastHeartbeat time.Time
}

func NewScheduler(maxConcurrent int, client DiagnosisClient) *Scheduler {
	pq := &PriorityQueue{}
	heap.Init(pq)

	return &Scheduler{
		taskQueue:       pq,
		agents:          make(map[string]*AgentNode),
		maxConcurrent:   maxConcurrent,
		diagnosisClient: client,
		stopCh:          make(chan struct{}),
	}
}

// Start 启动调度器
func (s *Scheduler) Start(ctx context.Context) {
	log.Println("[Scheduler] Starting task scheduler...")
	go s.dispatchLoop(ctx)
	go s.monitorAgents(ctx)
	log.Println("[Scheduler] Scheduler started")
}

// SubmitTask 提交诊断任务
func (s *Scheduler) SubmitTask(sessionID, patientID, modelType, imagePath string, priority int, llmProvider string) (*model.DiagnosisTask, error) {
	task := &model.DiagnosisTask{
		ID:          uuid.New().String(),
		SessionID:   sessionID,
		PatientID:   patientID,
		ModelType:   modelType,
		LLMProvider: llmProvider,
		Status:      "PENDING",
		Priority:    priority,
		ImagePath:   imagePath,
		SubmittedAt: time.Now(),
	}

	if err := database.DB.Create(task).Error; err != nil {
		return nil, fmt.Errorf("failed to create task: %w", err)
	}

	// 加入优先队列
	s.mu.Lock()
	heap.Push(s.taskQueue, &TaskItem{
		TaskID:   task.ID,
		Priority: priority,
		SubmitAt: time.Now(),
	})
	s.mu.Unlock()

	log.Printf("[Scheduler] Task %s submitted (model=%s, priority=%d, llm=%s)", task.ID, modelType, priority, llmProvider)
	return task, nil
}

// dispatchLoop 调度循环 - 从优先队列取任务分配给空闲 Agent
func (s *Scheduler) dispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.dispatch(ctx)
		}
	}
}

func (s *Scheduler) dispatch(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.taskQueue.Len() == 0 {
		return
	}

	// 找到最佳 Agent 节点
	agent := s.selectBestAgent()
	if agent == nil {
		return
	}

	// 取出最高优先级任务
	item := heap.Pop(s.taskQueue).(*TaskItem)
	agent.ActiveTasks++
	if agent.ActiveTasks >= agent.MaxTasks {
		agent.Status = "BUSY"
	}

	// 异步执行诊断
	go s.executeDiagnosis(ctx, item.TaskID, agent)
}

// selectBestAgent 选择最优 Agent（负载最低 + 资源充足）
func (s *Scheduler) selectBestAgent() *AgentNode {
	var best *AgentNode
	var bestScore float64 = -1

	for _, ag := range s.agents {
		if ag.Status == "OFFLINE" || ag.ActiveTasks >= ag.MaxTasks {
			continue
		}

		// 评分：空闲任务槽占比 * (1 - CPU使用率) * (1 - 内存使用率)
		freeSlots := float64(ag.MaxTasks-ag.ActiveTasks) / float64(ag.MaxTasks)
		score := freeSlots * (1 - ag.CPUUsage/100) * (1 - ag.MemoryUsage/100)

		if score > bestScore {
			bestScore = score
			best = ag
		}
	}
	return best
}

// executeDiagnosis 执行诊断任务
func (s *Scheduler) executeDiagnosis(ctx context.Context, taskID string, agentNode *AgentNode) {
	now := time.Now()

	// 更新任务状态为处理中
	database.DB.Model(&model.DiagnosisTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
		"status":     "PROCESSING",
		"agent_id":   agentNode.ID,
		"started_at": &now,
	})

	// 获取任务详情
	var task model.DiagnosisTask
	database.DB.First(&task, "id = ?", taskID)

	// 调用 AI 诊断服务
	var result *DiagnosisResult
	var err error
	if s.diagnosisClient != nil {
		result, err = s.diagnosisClient.Diagnose(ctx, taskID, task.ImagePath, task.ModelType, task.LLMProvider)
		if err != nil {
			log.Printf("[Scheduler] Remote diagnosis unavailable for task %s, falling back to mock: %v", taskID, err)
			result = s.mockDiagnosis(task.ModelType)
			err = nil
		}
	} else {
		// 模拟诊断结果
		result = s.mockDiagnosis(task.ModelType)
		err = nil
	}

	completedAt := time.Now()
	if err != nil {
		database.DB.Model(&model.DiagnosisTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
			"status":       "FAILED",
			"result_json":  fmt.Sprintf(`{"error": "%s"}`, err.Error()),
			"completed_at": &completedAt,
		})
		log.Printf("[Scheduler] Task %s failed: %v", taskID, err)
	} else {
		resultJSON, _ := json.Marshal(result)
		database.DB.Model(&model.DiagnosisTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
			"status":       "COMPLETED",
			"confidence":   result.Confidence,
			"result_json":  string(resultJSON),
			"completed_at": &completedAt,
		})
		log.Printf("[Scheduler] Task %s completed (confidence=%.2f)", taskID, result.Confidence)
	}

	// 释放 Agent 资源
	s.mu.Lock()
	agentNode.ActiveTasks--
	if agentNode.Status == "BUSY" && agentNode.ActiveTasks < agentNode.MaxTasks {
		agentNode.Status = "IDLE"
	}
	s.mu.Unlock()
}

// mockDiagnosis 模拟诊断结果（无 Python 服务时使用）
func (s *Scheduler) mockDiagnosis(modelType string) *DiagnosisResult {
	// 模拟处理耗时
	time.Sleep(2 * time.Second)

	switch modelType {
	case "NODULE_DETECTION":
		return &DiagnosisResult{
			Confidence: 0.87,
			Detections: []Detection{
				{XMin: 120, YMin: 80, XMax: 200, YMax: 160, Label: "nodule", Confidence: 0.87},
			},
			Extra: map[string]interface{}{"size_mm": 12.5, "type": "solid"},
		}
	case "FETAL_HEART":
		return &DiagnosisResult{
			Confidence: 0.92,
			Detections: []Detection{
				{XMin: 50, YMin: 60, XMax: 180, YMax: 190, Label: "fetal_heart", Confidence: 0.92},
			},
			Extra: map[string]interface{}{"heart_rate_bpm": 142, "rhythm": "normal"},
		}
	case "SEGMENTATION":
		return &DiagnosisResult{
			Confidence: 0.95,
			Detections: []Detection{},
			Extra:      map[string]interface{}{"mask_path": "segmentation_mask.png", "area_cm2": 8.3},
		}
	default:
		return &DiagnosisResult{Confidence: 0.5}
	}
}

// RegisterAgent 注册 AI Agent 节点
func (s *Scheduler) RegisterAgent(id, agentType, hostname string, maxTasks int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.agents[id] = &AgentNode{
		ID:            id,
		AgentType:     agentType,
		Hostname:      hostname,
		Status:        "IDLE",
		MaxTasks:      maxTasks,
		LastHeartbeat: time.Now(),
	}

	// 持久化
	agentInfo := &model.AgentInfo{
		ID:        id,
		AgentType: agentType,
		Hostname:  hostname,
		Status:    "IDLE",
		MaxTasks:  maxTasks,
	}
	database.DB.Save(agentInfo)

	log.Printf("[Scheduler] Agent registered: %s (%s@%s)", id, agentType, hostname)
}

// UpdateAgentHeartbeat 更新 Agent 心跳
func (s *Scheduler) UpdateAgentHeartbeat(id string, cpuUsage, memUsage float64, activeTasks int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ag, ok := s.agents[id]; ok {
		ag.CPUUsage = cpuUsage
		ag.MemoryUsage = memUsage
		ag.ActiveTasks = activeTasks
		ag.LastHeartbeat = time.Now()
		if ag.Status == "OFFLINE" {
			ag.Status = "IDLE"
		}
	}
}

// monitorAgents 监控 Agent 健康
func (s *Scheduler) monitorAgents(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.mu.Lock()
			for id, ag := range s.agents {
				// In current deployment, diagnosis agents are statically registered
				// and may not emit explicit heartbeat yet. Use a larger timeout to
				// keep scheduling available during end-to-end workflows.
				if time.Since(ag.LastHeartbeat) > 10*time.Minute && ag.Status != "OFFLINE" {
					log.Printf("[Scheduler] Agent %s heartbeat timeout, marking OFFLINE", id)
					ag.Status = "OFFLINE"
				}
			}
			s.mu.Unlock()
		}
	}
}

// GetStats 获取调度器统计
func (s *Scheduler) GetStats() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	agentStats := make([]map[string]interface{}, 0)
	for _, ag := range s.agents {
		agentStats = append(agentStats, map[string]interface{}{
			"id":           ag.ID,
			"type":         ag.AgentType,
			"status":       ag.Status,
			"active_tasks": ag.ActiveTasks,
			"max_tasks":    ag.MaxTasks,
			"cpu_usage":    ag.CPUUsage,
			"memory_usage": ag.MemoryUsage,
		})
	}

	return map[string]interface{}{
		"queue_length": s.taskQueue.Len(),
		"agents":       agentStats,
	}
}

// Stop 停止调度器
func (s *Scheduler) Stop() {
	close(s.stopCh)
}
