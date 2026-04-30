package agent

import (
	"container/heap"
	"testing"
	"time"
)

func TestPriorityQueue_Order(t *testing.T) {
	pq := &PriorityQueue{}
	heap.Init(pq)

	// 插入不同优先级的任务
	items := []*TaskItem{
		{TaskID: "low", Priority: 1, SubmitAt: time.Now()},
		{TaskID: "high", Priority: 10, SubmitAt: time.Now()},
		{TaskID: "medium", Priority: 5, SubmitAt: time.Now()},
	}

	for _, item := range items {
		heap.Push(pq, item)
	}

	// 应按优先级降序弹出
	first := heap.Pop(pq).(*TaskItem)
	if first.TaskID != "high" {
		t.Errorf("expected 'high', got '%s'", first.TaskID)
	}

	second := heap.Pop(pq).(*TaskItem)
	if second.TaskID != "medium" {
		t.Errorf("expected 'medium', got '%s'", second.TaskID)
	}

	third := heap.Pop(pq).(*TaskItem)
	if third.TaskID != "low" {
		t.Errorf("expected 'low', got '%s'", third.TaskID)
	}
}

func TestPriorityQueue_SamePriority_FIFO(t *testing.T) {
	pq := &PriorityQueue{}
	heap.Init(pq)

	t1 := time.Now()
	t2 := t1.Add(time.Second)
	t3 := t2.Add(time.Second)

	heap.Push(pq, &TaskItem{TaskID: "third", Priority: 5, SubmitAt: t3})
	heap.Push(pq, &TaskItem{TaskID: "first", Priority: 5, SubmitAt: t1})
	heap.Push(pq, &TaskItem{TaskID: "second", Priority: 5, SubmitAt: t2})

	// 同优先级应按提交时间排序
	first := heap.Pop(pq).(*TaskItem)
	if first.TaskID != "first" {
		t.Errorf("expected 'first', got '%s'", first.TaskID)
	}

	second := heap.Pop(pq).(*TaskItem)
	if second.TaskID != "second" {
		t.Errorf("expected 'second', got '%s'", second.TaskID)
	}
}

func TestScheduler_SelectBestAgent(t *testing.T) {
	scheduler := &Scheduler{
		agents: map[string]*AgentNode{
			"busy": {
				ID: "busy", Status: "BUSY", ActiveTasks: 10, MaxTasks: 10,
				CPUUsage: 90, MemoryUsage: 80,
			},
			"idle": {
				ID: "idle", Status: "IDLE", ActiveTasks: 1, MaxTasks: 10,
				CPUUsage: 20, MemoryUsage: 30,
			},
			"offline": {
				ID: "offline", Status: "OFFLINE", ActiveTasks: 0, MaxTasks: 10,
			},
		},
	}

	agent := scheduler.selectBestAgent()
	if agent == nil {
		t.Fatal("expected an agent, got nil")
	}
	if agent.ID != "idle" {
		t.Errorf("expected 'idle' agent, got '%s'", agent.ID)
	}
}

func TestScheduler_SelectBestAgent_AllBusy(t *testing.T) {
	scheduler := &Scheduler{
		agents: map[string]*AgentNode{
			"a": {ID: "a", Status: "BUSY", ActiveTasks: 10, MaxTasks: 10},
			"b": {ID: "b", Status: "OFFLINE", ActiveTasks: 0, MaxTasks: 10},
		},
	}

	agent := scheduler.selectBestAgent()
	if agent != nil {
		t.Errorf("expected nil, got agent '%s'", agent.ID)
	}
}
