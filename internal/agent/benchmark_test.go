package agent

import (
	"container/heap"
	"context"
	"testing"
	"time"
)

// BenchmarkPriorityQueue_PushPop 优先队列吞吐 benchmark
func BenchmarkPriorityQueue_PushPop(b *testing.B) {
	pq := &PriorityQueue{}
	heap.Init(pq)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		heap.Push(pq, &TaskItem{
			TaskID:   "task",
			Priority: i % 10,
			SubmitAt: time.Now(),
		})
		if pq.Len() > 100 {
			heap.Pop(pq)
		}
	}
}

// BenchmarkSelectBestAgent Agent 选择算法 benchmark
func BenchmarkSelectBestAgent(b *testing.B) {
	s := &Scheduler{
		agents: make(map[string]*AgentNode),
	}
	// 模拟 20 个 Agent 节点
	for i := 0; i < 20; i++ {
		s.agents[string(rune('A'+i))] = &AgentNode{
			ID:          string(rune('A' + i)),
			Status:      "IDLE",
			CPUUsage:    float64(i * 5),
			MemoryUsage: float64(i * 3),
			ActiveTasks: i % 5,
			MaxTasks:    10,
		}
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.selectBestAgent()
	}
}

// BenchmarkSchedulerSubmit 调度器提交 benchmark (不含 DB)
func BenchmarkSchedulerSubmit(b *testing.B) {
	pq := &PriorityQueue{}
	heap.Init(pq)

	s := &Scheduler{
		taskQueue:     pq,
		agents:        make(map[string]*AgentNode),
		maxConcurrent: 10,
		stopCh:        make(chan struct{}),
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.mu.Lock()
		heap.Push(s.taskQueue, &TaskItem{
			TaskID:   "bench-task",
			Priority: i % 10,
			SubmitAt: time.Now(),
		})
		s.mu.Unlock()
	}
}

// TestScheduler_MockDiagnosis 测试模拟诊断各模型类型
func TestScheduler_MockDiagnosis(t *testing.T) {
	s := &Scheduler{}

	modelTypes := []string{"NODULE_DETECTION", "FETAL_HEART", "SEGMENTATION", "UNKNOWN"}
	for _, mt := range modelTypes {
		t.Run(mt, func(t *testing.T) {
			result := s.mockDiagnosis(mt)
			if result == nil {
				t.Fatal("expected non-nil result")
			}
			if result.Confidence <= 0 {
				t.Errorf("expected positive confidence, got %f", result.Confidence)
			}
		})
	}
}

// TestScheduler_DispatchNoAgent 测试无可用 Agent 时调度不崩溃
func TestScheduler_DispatchNoAgent(t *testing.T) {
	pq := &PriorityQueue{}
	heap.Init(pq)

	s := &Scheduler{
		taskQueue: pq,
		agents:    make(map[string]*AgentNode),
		stopCh:    make(chan struct{}),
	}

	heap.Push(pq, &TaskItem{TaskID: "t1", Priority: 5, SubmitAt: time.Now()})

	ctx := context.Background()
	s.dispatch(ctx) // should not panic

	if pq.Len() != 1 {
		t.Errorf("task should remain in queue when no agent available, got len=%d", pq.Len())
	}
}
