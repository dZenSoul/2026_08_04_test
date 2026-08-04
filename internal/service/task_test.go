package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/taskcache"
)

type taskRepositoryStub struct {
	createInput domain.CreateTask
	listFilter  domain.TaskFilter
	listCalls   int
	listResult  domain.TaskPage
	listErr     error
	authErr     error
	updateTeam  uint64
}

func (r *taskRepositoryStub) Create(_ context.Context, _ uint64, input domain.CreateTask) (domain.Task, error) {
	r.createInput = input
	return domain.Task{TeamID: input.TeamID, Title: input.Title, Status: input.Status}, nil
}
func (r *taskRepositoryStub) List(_ context.Context, _ uint64, filter domain.TaskFilter) (domain.TaskPage, error) {
	r.listFilter = filter
	r.listCalls++
	if r.listResult.Page != 0 || r.listErr != nil {
		return r.listResult, r.listErr
	}
	return domain.TaskPage{Page: filter.Page, PageSize: filter.PageSize}, r.listErr
}
func (r *taskRepositoryStub) AuthorizeList(context.Context, uint64, uint64) error { return r.authErr }
func (r *taskRepositoryStub) Update(context.Context, uint64, uint64, domain.UpdateTask) (domain.Task, error) {
	return domain.Task{TeamID: r.updateTeam}, nil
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

type taskCacheStub struct {
	page         domain.TaskPage
	getErr       error
	setErr       error
	setCalls     int
	invalidated  []uint64
	ttl          time.Duration
	storedFilter domain.TaskFilter
	generation   string
}

func (c *taskCacheStub) Get(context.Context, domain.TaskFilter) (domain.TaskPage, string, error) {
	return c.page, c.generation, c.getErr
}
func (c *taskCacheStub) Set(_ context.Context, filter domain.TaskFilter, generation string, page domain.TaskPage, ttl time.Duration) error {
	c.setCalls++
	c.storedFilter, c.generation, c.page, c.ttl = filter, generation, page, ttl
	return c.setErr
}
func (c *taskCacheStub) InvalidateTeam(_ context.Context, teamID uint64) error {
	c.invalidated = append(c.invalidated, teamID)
	return nil
}

func TestTaskListCacheHitSkipsRepositoryAfterAuthorization(t *testing.T) {
	repository := &taskRepositoryStub{}
	want := domain.TaskPage{Items: []domain.Task{{ID: 7}}, Page: 1, PageSize: 20, Total: 1}
	cache := &taskCacheStub{page: want, generation: "1"}
	svc := NewTaskService(repository, WithTaskListCache(cache, 5*time.Minute))

	got, err := svc.List(context.Background(), 3, domain.TaskFilter{TeamID: 2})
	if err != nil || got.Items[0].ID != 7 {
		t.Fatalf("List() = %+v, %v", got, err)
	}
	if repository.listCalls != 0 {
		t.Fatalf("repository List calls = %d, want 0", repository.listCalls)
	}
}

func TestTaskListCacheMissFallsBackAndStoresForConfiguredTTL(t *testing.T) {
	want := domain.TaskPage{Items: []domain.Task{{ID: 8}}, Page: 1, PageSize: 20, Total: 1}
	repository := &taskRepositoryStub{listResult: want}
	cache := &taskCacheStub{getErr: taskcache.ErrMiss, generation: "1"}
	svc := NewTaskService(repository, WithTaskListCache(cache, 5*time.Minute))

	got, err := svc.List(context.Background(), 3, domain.TaskFilter{TeamID: 2})
	if err != nil || got.Items[0].ID != 8 {
		t.Fatalf("List() = %+v, %v", got, err)
	}
	if repository.listCalls != 1 || cache.setCalls != 1 || cache.ttl != 5*time.Minute {
		t.Fatalf("fallback calls/ttl = %d/%d/%v", repository.listCalls, cache.setCalls, cache.ttl)
	}
}

func TestTaskListCacheErrorFallsBackAndAuthorizationFailureDoesNotReadCache(t *testing.T) {
	repository := &taskRepositoryStub{listResult: domain.TaskPage{Page: 1}, authErr: domain.ErrForbidden}
	cache := &taskCacheStub{getErr: errors.New("redis unavailable"), generation: "1"}
	svc := NewTaskService(repository, WithTaskListCache(cache, 5*time.Minute))
	if _, err := svc.List(context.Background(), 3, domain.TaskFilter{TeamID: 2}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("List() error = %v, want forbidden", err)
	}

	repository.authErr = nil
	if _, err := svc.List(context.Background(), 3, domain.TaskFilter{TeamID: 2}); err != nil {
		t.Fatalf("fallback List() error = %v", err)
	}
	if repository.listCalls != 1 || cache.setCalls != 1 {
		t.Fatalf("fallback calls = repository %d, set %d", repository.listCalls, cache.setCalls)
	}
}

func TestTaskMutationsInvalidateTeamLists(t *testing.T) {
	repository := &taskRepositoryStub{updateTeam: 9}
	cache := &taskCacheStub{}
	svc := NewTaskService(repository, WithTaskListCache(cache, 5*time.Minute))
	if _, err := svc.Create(context.Background(), 1, domain.CreateTask{TeamID: 9, Title: "Work"}); err != nil {
		t.Fatal(err)
	}
	title := "Updated"
	if _, err := svc.Update(context.Background(), 1, 4, domain.UpdateTask{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if len(cache.invalidated) != 2 || cache.invalidated[0] != 9 || cache.invalidated[1] != 9 {
		t.Fatalf("invalidated teams = %v, want [9 9]", cache.invalidated)
	}
}
