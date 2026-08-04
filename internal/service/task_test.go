package service

import (
	"context"
	"errors"
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
)

type taskRepositoryStub struct {
	createInput domain.CreateTask
	listFilter  domain.TaskFilter
}

func (r *taskRepositoryStub) Create(_ context.Context, _ uint64, input domain.CreateTask) (domain.Task, error) {
	r.createInput = input
	return domain.Task{Title: input.Title, Status: input.Status}, nil
}
func (r *taskRepositoryStub) List(_ context.Context, _ uint64, filter domain.TaskFilter) (domain.TaskPage, error) {
	r.listFilter = filter
	return domain.TaskPage{Page: filter.Page, PageSize: filter.PageSize}, nil
}
func (*taskRepositoryStub) Update(context.Context, uint64, uint64, domain.UpdateTask) (domain.Task, error) {
	return domain.Task{}, nil
}
func (*taskRepositoryStub) History(context.Context, uint64, uint64, int, int) (domain.HistoryPage, error) {
	return domain.HistoryPage{}, nil
}

func TestTaskCreateNormalizesAndDefaults(t *testing.T) {
	repository := &taskRepositoryStub{}
	svc := NewTaskService(repository)
	task, err := svc.Create(context.Background(), 1, domain.CreateTask{TeamID: 2, Title: "  Work  "})
	if err != nil {
		t.Fatal(err)
	}
	if task.Title != "Work" || task.Status != domain.TaskStatusTodo {
		t.Fatalf("unexpected task: %+v", task)
	}
}
func TestTaskPaginationValidation(t *testing.T) {
	repository := &taskRepositoryStub{}
	svc := NewTaskService(repository)
	if _, err := svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 2}); err != nil {
		t.Fatal(err)
	}
	if repository.listFilter.Page != 1 || repository.listFilter.PageSize != DefaultPageSize {
		t.Fatalf("defaults not applied: %+v", repository.listFilter)
	}
	_, err := svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 2, Page: 1, PageSize: MaxPageSize + 1})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("error = %v, want validation", err)
	}
}
func TestTaskRejectsInvalidStatusAndEmptyUpdate(t *testing.T) {
	svc := NewTaskService(&taskRepositoryStub{})
	_, err := svc.Create(context.Background(), 1, domain.CreateTask{TeamID: 2, Title: "Work", Status: "unknown"})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("create error = %v", err)
	}
	_, err = svc.Update(context.Background(), 1, 1, domain.UpdateTask{})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("update error = %v", err)
	}
}
