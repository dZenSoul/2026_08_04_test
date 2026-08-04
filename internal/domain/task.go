package domain

import (
	"encoding/json"
	"time"
)

type TaskStatus string

const (
	TaskStatusTodo       TaskStatus = "todo"
	TaskStatusInProgress TaskStatus = "in_progress"
	TaskStatusDone       TaskStatus = "done"
)

func (s TaskStatus) Valid() bool {
	return s == TaskStatusTodo || s == TaskStatusInProgress || s == TaskStatusDone
}

// CanTransitionTo describes the task state machine. Repeating a status is a no-op;
// every real transition is allowed so that completed work can be reopened.
func (s TaskStatus) CanTransitionTo(next TaskStatus) bool {
	return s.Valid() && next.Valid()
}

type Task struct {
	ID          uint64
	TeamID      uint64
	CreatedBy   uint64
	AssigneeID  *uint64
	Title       string
	Description *string
	Status      TaskStatus
	CompletedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CreateTask struct {
	TeamID      uint64
	AssigneeID  *uint64
	Title       string
	Description *string
	Status      TaskStatus
}

// UpdateTask uses pointer fields to distinguish an omitted field from its zero value.
// SetAssignee and SetDescription allow clients to explicitly write JSON null.
type UpdateTask struct {
	Title          *string
	Description    *string
	SetDescription bool
	AssigneeID     *uint64
	SetAssignee    bool
	Status         *TaskStatus
}

type TaskFilter struct {
	TeamID     uint64
	Status     *TaskStatus
	AssigneeID *uint64
	Page       int
	PageSize   int
}

type TaskPage struct {
	Items    []Task
	Page     int
	PageSize int
	Total    uint64
}

type TaskHistory struct {
	ID        uint64
	TaskID    uint64
	ChangedBy uint64
	EventType string
	OldValues json.RawMessage
	NewValues json.RawMessage
	CreatedAt time.Time
}

type HistoryPage struct {
	Items    []TaskHistory
	Page     int
	PageSize int
	Total    uint64
}
