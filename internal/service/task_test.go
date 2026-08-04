package service

import (
	"context"
	"errors"
	"strings"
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
	createErr   error
	updateErr   error
	historyPage domain.HistoryPage
	historyErr  error
	historyArgs [2]int
}

func (r *taskRepositoryStub) Create(_ context.Context, _ uint64, input domain.CreateTask) (domain.Task, error) {
	r.createInput = input
	return domain.Task{TeamID: input.TeamID, Title: input.Title, Status: input.Status}, r.createErr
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
	return domain.Task{TeamID: r.updateTeam}, r.updateErr
}
func (r *taskRepositoryStub) History(_ context.Context, _, _ uint64, page, pageSize int) (domain.HistoryPage, error) {
	r.historyArgs = [2]int{page, pageSize}
	return r.historyPage, r.historyErr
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

func TestTaskCreateValidationMatrix(t *testing.T) {
	zero := uint64(0)
	longDescription := strings.Repeat("x", 65536)
	tests := []domain.CreateTask{
		{Title: "work"},
		{TeamID: 1, Title: "   "},
		{TeamID: 1, Title: strings.Repeat("я", 256)},
		{TeamID: 1, Title: "work", Description: &longDescription},
		{TeamID: 1, Title: "work", AssigneeID: &zero},
	}
	for index, input := range tests {
		if _, err := NewTaskService(&taskRepositoryStub{}).Create(context.Background(), 1, input); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("case %d: error = %v, want validation", index, err)
		}
	}
}

func TestTaskUpdateValidationAndHistory(t *testing.T) {
	zero := uint64(0)
	empty := " "
	longDescription := strings.Repeat("x", 65536)
	invalidStatus := domain.TaskStatus("invalid")
	tests := []struct {
		id    uint64
		input domain.UpdateTask
		want  error
	}{
		{0, domain.UpdateTask{Title: &empty}, domain.ErrNotFound},
		{1, domain.UpdateTask{Title: &empty}, domain.ErrValidation},
		{1, domain.UpdateTask{SetDescription: true, Description: &longDescription}, domain.ErrValidation},
		{1, domain.UpdateTask{SetAssignee: true, AssigneeID: &zero}, domain.ErrValidation},
		{1, domain.UpdateTask{Status: &invalidStatus}, domain.ErrValidation},
	}
	for index, test := range tests {
		if _, err := NewTaskService(&taskRepositoryStub{}).Update(context.Background(), 1, test.id, test.input); !errors.Is(err, test.want) {
			t.Errorf("case %d: error = %v, want %v", index, err, test.want)
		}
	}

	repository := &taskRepositoryStub{historyPage: domain.HistoryPage{Total: 2}}
	page, err := NewTaskService(repository).History(context.Background(), 1, 9, 0, 0)
	if err != nil || page.Total != 2 || repository.historyArgs != [2]int{1, DefaultPageSize} {
		t.Fatalf("History() = %+v, %v; args=%v", page, err, repository.historyArgs)
	}
	if _, err = NewTaskService(repository).History(context.Background(), 1, 0, 1, 20); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("zero task History() error = %v", err)
	}
	if _, err = NewTaskService(repository).History(context.Background(), 1, 9, -1, 20); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("invalid page History() error = %v", err)
	}
}

type taskCacheStub struct {
	page          domain.TaskPage
	getErr        error
	setErr        error
	setCalls      int
	invalidated   []uint64
	ttl           time.Duration
	storedFilter  domain.TaskFilter
	generation    string
	invalidateErr error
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
	return c.invalidateErr
}

type cacheObserverStub struct{ events []taskcache.Event }

func (o *cacheObserverStub) ObserveTaskCache(_ context.Context, event taskcache.Event, _ error) {
	o.events = append(o.events, event)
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

func TestTaskCacheFailuresAreObservedAndDoNotBreakDatabaseResult(t *testing.T) {
	repository := &taskRepositoryStub{listResult: domain.TaskPage{Page: 1, Total: 1}, updateTeam: 9}
	cache := &taskCacheStub{getErr: errors.New("redis down"), invalidateErr: errors.New("redis down")}
	observer := &cacheObserverStub{}
	svc := NewTaskService(repository, WithTaskListCache(cache, time.Minute), WithTaskCacheObserver(observer))
	if page, err := svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 9}); err != nil || page.Total != 1 {
		t.Fatalf("List() = %+v, %v", page, err)
	}
	if cache.setCalls != 0 {
		t.Fatal("cache Set called without a safe generation token")
	}
	title := "updated"
	if _, err := svc.Update(context.Background(), 1, 1, domain.UpdateTask{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if len(observer.events) != 2 || observer.events[0] != taskcache.EventError || observer.events[1] != taskcache.EventError {
		t.Fatalf("observed events = %v", observer.events)
	}
}
