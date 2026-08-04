package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/repository"
)

const MaxCommentBodyBytes = 65535

type CommentService struct{ comments repository.CommentRepository }

func NewCommentService(comments repository.CommentRepository) *CommentService {
	return &CommentService{comments: comments}
}

func (s *CommentService) Create(ctx context.Context, actorID, taskID uint64, body string) (domain.TaskComment, error) {
	if taskID == 0 {
		return domain.TaskComment{}, domain.ErrNotFound
	}
	body = strings.TrimSpace(body)
	if body == "" || len([]byte(body)) > MaxCommentBodyBytes {
		return domain.TaskComment{}, fmt.Errorf("%w: body must contain 1 to %d bytes", domain.ErrValidation, MaxCommentBodyBytes)
	}
	return s.comments.Create(ctx, actorID, taskID, body)
}

func (s *CommentService) List(ctx context.Context, actorID, taskID uint64, page, pageSize int) (domain.CommentPage, error) {
	if taskID == 0 {
		return domain.CommentPage{}, domain.ErrNotFound
	}
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = DefaultPageSize
	}
	if err := validatePage(page, pageSize); err != nil {
		return domain.CommentPage{}, err
	}
	return s.comments.List(ctx, actorID, taskID, page, pageSize)
}
