package repository

import (
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
)

func uint64Pointer(value uint64) *uint64 { return &value }

func TestCanEditTaskMatrix(t *testing.T) {
	task := domain.Task{CreatedBy: 10, AssigneeID: uint64Pointer(11)}
	tests := []struct {
		name  string
		role  domain.Role
		actor uint64
		want  bool
	}{
		{"owner", domain.RoleOwner, 1, true}, {"admin", domain.RoleAdmin, 2, true},
		{"creator", domain.RoleMember, 10, true}, {"assignee", domain.RoleMember, 11, true},
		{"unrelated member", domain.RoleMember, 12, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := canEditTask(test.role, test.actor, task); got != test.want {
				t.Fatalf("canEditTask() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestChangedValuesContainsOnlyRealChanges(t *testing.T) {
	description := "same"
	old := domain.Task{Title: "old", Description: &description, Status: domain.TaskStatusTodo}
	next := old
	next.Title = "new"
	before, after := changedValues(old, next)
	if len(before) != 1 || len(after) != 1 || before["title"] != "old" || after["title"] != "new" {
		t.Fatalf("unexpected audit values: old=%v new=%v", before, after)
	}
	noneBefore, noneAfter := changedValues(next, next)
	if len(noneBefore) != 0 || len(noneAfter) != 0 {
		t.Fatalf("unchanged task produced audit values: old=%v new=%v", noneBefore, noneAfter)
	}
}

func TestChangedValuesOmitsUnchangedCompletedAt(t *testing.T) {
	old := domain.Task{Status: domain.TaskStatusTodo}
	next := old
	next.Status = domain.TaskStatusInProgress
	before, after := changedValues(old, next)
	if len(before) != 1 || len(after) != 1 {
		t.Fatalf("status-only change produced unrelated audit values: old=%v new=%v", before, after)
	}
}
