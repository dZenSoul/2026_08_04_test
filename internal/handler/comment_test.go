package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/service"
)

type handlerCommentRepository struct {
	created domain.TaskComment
	err     error
}

func (r *handlerCommentRepository) Create(_ context.Context, actorID, taskID uint64, body string) (domain.TaskComment, error) {
	if r.err != nil {
		return domain.TaskComment{}, r.err
	}
	r.created = domain.TaskComment{ID: 3, TaskID: taskID, AuthorID: actorID, Body: body, CreatedAt: time.Unix(1, 0).UTC()}
	return r.created, nil
}

func (r *handlerCommentRepository) List(_ context.Context, _, taskID uint64, page, pageSize int) (domain.CommentPage, error) {
	if r.err != nil {
		return domain.CommentPage{}, r.err
	}
	return domain.CommentPage{Items: []domain.TaskComment{r.created}, Page: page, PageSize: pageSize, Total: 1}, nil
}

func commentRequest(method, target, body string) *http.Request {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	return request.WithContext(authctx.WithUserID(request.Context(), 7))
}

func TestCommentEndpointsCreateAndList(t *testing.T) {
	repository := &handlerCommentRepository{}
	comments := service.NewCommentService(repository)
	handler := NewTaskEndpoints(service.NewTaskService(&taskRepositoryStubForHandler{}), comments).Item

	created := httptest.NewRecorder()
	handler.ServeHTTP(created, commentRequest(http.MethodPost, "/api/v1/tasks/2/comments", `{"body":" hello "}`))
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"author_id":7`) || strings.Contains(created.Body.String(), "password") {
		t.Fatalf("create response = %d %s", created.Code, created.Body.String())
	}

	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, commentRequest(http.MethodGet, "/api/v1/tasks/2/comments?page=1&page_size=10", ""))
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"page_size":10`) {
		t.Fatalf("list response = %d %s", listed.Code, listed.Body.String())
	}
}

func TestCommentEndpointsMapValidationAndMissingTask(t *testing.T) {
	repository := &handlerCommentRepository{}
	handler := NewTaskEndpoints(service.NewTaskService(&taskRepositoryStubForHandler{}), service.NewCommentService(repository)).Item

	empty := httptest.NewRecorder()
	handler.ServeHTTP(empty, commentRequest(http.MethodPost, "/api/v1/tasks/2/comments", `{"body":" "}`))
	if empty.Code != http.StatusBadRequest {
		t.Fatalf("empty body status = %d", empty.Code)
	}

	repository.err = domain.ErrNotFound
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, commentRequest(http.MethodGet, "/api/v1/tasks/99/comments", ""))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing task status = %d", missing.Code)
	}
}

type taskRepositoryStubForHandler struct{}

func (*taskRepositoryStubForHandler) Create(context.Context, uint64, domain.CreateTask) (domain.Task, error) {
	return domain.Task{}, nil
}
func (*taskRepositoryStubForHandler) List(context.Context, uint64, domain.TaskFilter) (domain.TaskPage, error) {
	return domain.TaskPage{}, nil
}
func (*taskRepositoryStubForHandler) Update(context.Context, uint64, uint64, domain.UpdateTask) (domain.Task, error) {
	return domain.Task{}, nil
}
func (*taskRepositoryStubForHandler) History(context.Context, uint64, uint64, int, int) (domain.HistoryPage, error) {
	return domain.HistoryPage{}, nil
}
