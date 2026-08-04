package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/repository"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

type TaskService struct{ tasks repository.TaskRepository }

func NewTaskService(tasks repository.TaskRepository) *TaskService { return &TaskService{tasks: tasks} }

func validateTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" || utf8.RuneCountInString(title) > 255 {
		return "", fmt.Errorf("%w: title must contain 1 to 255 characters", domain.ErrValidation)
	}
	return title, nil
}

func validateDescription(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*value)
	if len(v) > 65535 {
		return nil, fmt.Errorf("%w: description is too long", domain.ErrValidation)
	}
	return &v, nil
}

func validatePage(page, pageSize int) error {
	if page < 1 || pageSize < 1 || pageSize > MaxPageSize {
		return fmt.Errorf("%w: page must be positive and page_size must be between 1 and %d", domain.ErrValidation, MaxPageSize)
	}
	return nil
}

func (s *TaskService) Create(ctx context.Context, actorID uint64, input domain.CreateTask) (domain.Task, error) {
	if input.TeamID == 0 {
		return domain.Task{}, fmt.Errorf("%w: team_id is required", domain.ErrValidation)
	}
	title, err := validateTitle(input.Title)
	if err != nil {
		return domain.Task{}, err
	}
	input.Title = title
	input.Description, err = validateDescription(input.Description)
	if err != nil {
		return domain.Task{}, err
	}
	if input.AssigneeID != nil && *input.AssigneeID == 0 {
		return domain.Task{}, fmt.Errorf("%w: assignee_id must be positive", domain.ErrValidation)
	}
	if input.Status == "" {
		input.Status = domain.TaskStatusTodo
	}
	if !input.Status.Valid() {
		return domain.Task{}, fmt.Errorf("%w: invalid status", domain.ErrValidation)
	}
	return s.tasks.Create(ctx, actorID, input)
}

func (s *TaskService) List(ctx context.Context, actorID uint64, filter domain.TaskFilter) (domain.TaskPage, error) {
	if filter.TeamID == 0 {
		return domain.TaskPage{}, fmt.Errorf("%w: team_id is required", domain.ErrValidation)
	}
	if filter.Status != nil && !filter.Status.Valid() {
		return domain.TaskPage{}, fmt.Errorf("%w: invalid status", domain.ErrValidation)
	}
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.PageSize == 0 {
		filter.PageSize = DefaultPageSize
	}
	if err := validatePage(filter.Page, filter.PageSize); err != nil {
		return domain.TaskPage{}, err
	}
	return s.tasks.List(ctx, actorID, filter)
}

func (s *TaskService) Update(ctx context.Context, actorID, taskID uint64, input domain.UpdateTask) (domain.Task, error) {
	if taskID == 0 {
		return domain.Task{}, domain.ErrNotFound
	}
	if input.Title != nil {
		title, err := validateTitle(*input.Title)
		if err != nil {
			return domain.Task{}, err
		}
		input.Title = &title
	}
	if input.SetDescription {
		value, err := validateDescription(input.Description)
		if err != nil {
			return domain.Task{}, err
		}
		input.Description = value
	}
	if input.SetAssignee && input.AssigneeID != nil && *input.AssigneeID == 0 {
		return domain.Task{}, fmt.Errorf("%w: assignee_id must be positive", domain.ErrValidation)
	}
	if input.Status != nil && !input.Status.Valid() {
		return domain.Task{}, fmt.Errorf("%w: invalid status", domain.ErrValidation)
	}
	if input.Title == nil && !input.SetDescription && !input.SetAssignee && input.Status == nil {
		return domain.Task{}, fmt.Errorf("%w: no fields to update", domain.ErrValidation)
	}
	return s.tasks.Update(ctx, actorID, taskID, input)
}

func (s *TaskService) History(ctx context.Context, actorID, taskID uint64, page, pageSize int) (domain.HistoryPage, error) {
	if taskID == 0 {
		return domain.HistoryPage{}, domain.ErrNotFound
	}
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = DefaultPageSize
	}
	if err := validatePage(page, pageSize); err != nil {
		return domain.HistoryPage{}, err
	}
	return s.tasks.History(ctx, actorID, taskID, page, pageSize)
}
