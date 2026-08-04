package redis

import (
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
)

func TestTaskListKeyIncludesTeamFiltersSortAndPagination(t *testing.T) {
	status := domain.TaskStatusTodo
	assignee := uint64(42)
	filter := domain.TaskFilter{TeamID: 7, Status: &status, AssigneeID: &assignee, Page: 3, PageSize: 50}
	key := taskListKey(filter, "11")
	for _, part := range []string{"task-list:v1", "team:7", "g:11", "status:todo", "assignee:42", "sort:created_at-desc,id-desc", "page:3", "size:50"} {
		if !strings.Contains(key, part) {
			t.Errorf("key %q does not contain %q", key, part)
		}
	}

	other := filter
	other.Page = 4
	if taskListKey(other, "11") == key {
		t.Fatal("different pagination produced the same key")
	}
}
