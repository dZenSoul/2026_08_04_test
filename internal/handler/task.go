package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/service"
)

type TaskEndpoints struct {
	Collection http.Handler
	Item       http.Handler
}
type taskHandler struct {
	service  *service.TaskService
	comments *service.CommentService
}

type createTaskRequest struct {
	TeamID      uint64            `json:"team_id"`
	AssigneeID  *uint64           `json:"assignee_id"`
	Title       string            `json:"title"`
	Description *string           `json:"description"`
	Status      domain.TaskStatus `json:"status"`
}
type updateTaskRequest struct {
	Title       *string            `json:"title"`
	Description json.RawMessage    `json:"description"`
	AssigneeID  json.RawMessage    `json:"assignee_id"`
	Status      *domain.TaskStatus `json:"status"`
}
type taskResponse struct {
	ID          uint64            `json:"id"`
	TeamID      uint64            `json:"team_id"`
	CreatedBy   uint64            `json:"created_by"`
	AssigneeID  *uint64           `json:"assignee_id"`
	Title       string            `json:"title"`
	Description *string           `json:"description"`
	Status      domain.TaskStatus `json:"status"`
	CompletedAt *time.Time        `json:"completed_at"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}
type historyResponse struct {
	ID        uint64          `json:"id"`
	TaskID    uint64          `json:"task_id"`
	AuthorID  uint64          `json:"author_id"`
	EventType string          `json:"event_type"`
	OldValues json.RawMessage `json:"old_values"`
	NewValues json.RawMessage `json:"new_values"`
	CreatedAt time.Time       `json:"created_at"`
}
type createCommentRequest struct {
	Body string `json:"body"`
}
type commentResponse struct {
	ID        uint64    `json:"id"`
	TaskID    uint64    `json:"task_id"`
	AuthorID  uint64    `json:"author_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}
type pageResponse struct {
	Items    any    `json:"items"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	Total    uint64 `json:"total"`
}

func NewTaskEndpoints(s *service.TaskService, commentServices ...*service.CommentService) TaskEndpoints {
	h := &taskHandler{service: s}
	if len(commentServices) > 0 {
		h.comments = commentServices[0]
	}
	return TaskEndpoints{Collection: http.HandlerFunc(h.collection), Item: http.HandlerFunc(h.item)}
}

func actorID(w http.ResponseWriter, r *http.Request) (uint64, bool) {
	id, ok := authctx.UserID(r.Context())
	if !ok {
		WriteDomainError(w, domain.ErrUnauthorized)
	}
	return id, ok
}

func (h *taskHandler) collection(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost:
		var request createTaskRequest
		if decodeRequest(w, r, &request) != nil {
			WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
			return
		}
		task, err := h.service.Create(r.Context(), actor, domain.CreateTask{TeamID: request.TeamID, AssigneeID: request.AssigneeID, Title: request.Title, Description: request.Description, Status: request.Status})
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		WriteSuccess(w, http.StatusCreated, toTaskResponse(task))
	case http.MethodGet:
		filter, err := parseTaskFilter(r)
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		result, err := h.service.List(r.Context(), actor, filter)
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		items := make([]taskResponse, 0, len(result.Items))
		for _, task := range result.Items {
			items = append(items, toTaskResponse(task))
		}
		WriteSuccess(w, http.StatusOK, pageResponse{Items: items, Page: result.Page, PageSize: result.PageSize, Total: result.Total})
	default:
		w.Header().Set("Allow", "GET, POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func parsePositive(raw, name string, required bool) (uint64, error) {
	if raw == "" && !required {
		return 0, nil
	}
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || v == 0 {
		return 0, domain.ErrValidation
	}
	return v, nil
}
func parseIntDefault(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, domain.ErrValidation
	}
	return v, nil
}
func parseTaskFilter(r *http.Request) (domain.TaskFilter, error) {
	q := r.URL.Query()
	team, err := parsePositive(q.Get("team_id"), "team_id", true)
	if err != nil {
		return domain.TaskFilter{}, err
	}
	page, err := parseIntDefault(q.Get("page"))
	if err != nil {
		return domain.TaskFilter{}, err
	}
	size, err := parseIntDefault(q.Get("page_size"))
	if err != nil {
		return domain.TaskFilter{}, err
	}
	f := domain.TaskFilter{TeamID: team, Page: page, PageSize: size}
	if raw := q.Get("status"); raw != "" {
		v := domain.TaskStatus(raw)
		f.Status = &v
	}
	if raw := q.Get("assignee_id"); raw != "" {
		v, e := parsePositive(raw, "assignee_id", true)
		if e != nil {
			return f, e
		}
		f.AssigneeID = &v
	}
	return f, nil
}

func (h *taskHandler) item(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(w, r)
	if !ok {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
	idText, suffix, hasSuffix := strings.Cut(path, "/")
	taskID, err := strconv.ParseUint(idText, 10, 64)
	if err != nil || taskID == 0 {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
		return
	}
	if hasSuffix {
		if suffix == "comments" && h.comments != nil {
			h.taskComments(w, r, actor, taskID)
			return
		}
		if suffix != "history" || r.Method != http.MethodGet {
			WriteError(w, http.StatusNotFound, "not_found", "route not found")
			return
		}
		page, e := parseIntDefault(r.URL.Query().Get("page"))
		if e != nil {
			WriteDomainError(w, e)
			return
		}
		size, e := parseIntDefault(r.URL.Query().Get("page_size"))
		if e != nil {
			WriteDomainError(w, e)
			return
		}
		result, e := h.service.History(r.Context(), actor, taskID, page, size)
		if e != nil {
			WriteDomainError(w, e)
			return
		}
		items := make([]historyResponse, 0, len(result.Items))
		for _, entry := range result.Items {
			items = append(items, historyResponse{ID: entry.ID, TaskID: entry.TaskID, AuthorID: entry.AuthorID, EventType: entry.EventType, OldValues: entry.OldValues, NewValues: entry.NewValues, CreatedAt: entry.CreatedAt})
		}
		WriteSuccess(w, http.StatusOK, pageResponse{Items: items, Page: result.Page, PageSize: result.PageSize, Total: result.Total})
		return
	}
	if r.Method != http.MethodPut {
		methodNotAllowed(w, http.MethodPut)
		return
	}
	var request updateTaskRequest
	if decodeRequest(w, r, &request) != nil {
		WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
		return
	}
	input, e := request.domain()
	if e != nil {
		WriteDomainError(w, e)
		return
	}
	task, e := h.service.Update(r.Context(), actor, taskID, input)
	if e != nil {
		WriteDomainError(w, e)
		return
	}
	WriteSuccess(w, http.StatusOK, toTaskResponse(task))
}

func (h *taskHandler) taskComments(w http.ResponseWriter, r *http.Request, actorID, taskID uint64) {
	switch r.Method {
	case http.MethodPost:
		var request createCommentRequest
		if decodeRequest(w, r, &request) != nil {
			WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
			return
		}
		comment, err := h.comments.Create(r.Context(), actorID, taskID, request.Body)
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		WriteSuccess(w, http.StatusCreated, toCommentResponse(comment))
	case http.MethodGet:
		page, err := parseIntDefault(r.URL.Query().Get("page"))
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		pageSize, err := parseIntDefault(r.URL.Query().Get("page_size"))
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		result, err := h.comments.List(r.Context(), actorID, taskID, page, pageSize)
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		items := make([]commentResponse, 0, len(result.Items))
		for _, comment := range result.Items {
			items = append(items, toCommentResponse(comment))
		}
		WriteSuccess(w, http.StatusOK, pageResponse{Items: items, Page: result.Page, PageSize: result.PageSize, Total: result.Total})
	default:
		w.Header().Set("Allow", "GET, POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (r updateTaskRequest) domain() (domain.UpdateTask, error) {
	input := domain.UpdateTask{Title: r.Title, Status: r.Status}
	if len(r.Description) > 0 {
		input.SetDescription = true
		if !bytes.Equal(bytes.TrimSpace(r.Description), []byte("null")) {
			var v string
			if json.Unmarshal(r.Description, &v) != nil {
				return input, domain.ErrValidation
			}
			input.Description = &v
		}
	}
	if len(r.AssigneeID) > 0 {
		input.SetAssignee = true
		if !bytes.Equal(bytes.TrimSpace(r.AssigneeID), []byte("null")) {
			var v uint64
			if json.Unmarshal(r.AssigneeID, &v) != nil {
				return input, domain.ErrValidation
			}
			input.AssigneeID = &v
		}
	}
	return input, nil
}
func toTaskResponse(t domain.Task) taskResponse {
	return taskResponse{ID: t.ID, TeamID: t.TeamID, CreatedBy: t.CreatedBy, AssigneeID: t.AssigneeID, Title: t.Title, Description: t.Description, Status: t.Status, CompletedAt: t.CompletedAt, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

func toCommentResponse(comment domain.TaskComment) commentResponse {
	return commentResponse{ID: comment.ID, TaskID: comment.TaskID, AuthorID: comment.AuthorID, Body: comment.Body, CreatedAt: comment.CreatedAt}
}
