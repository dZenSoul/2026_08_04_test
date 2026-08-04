package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
)

type commentRepositoryStub struct {
	body     string
	page     int
	pageSize int
	err      error
}

func (r *commentRepositoryStub) Create(_ context.Context, _, _ uint64, body string) (domain.TaskComment, error) {
	r.body = body
	return domain.TaskComment{Body: body}, r.err
}

func (r *commentRepositoryStub) List(_ context.Context, _, _ uint64, page, pageSize int) (domain.CommentPage, error) {
	r.page, r.pageSize = page, pageSize
	return domain.CommentPage{Page: page, PageSize: pageSize}, r.err
}

func TestCommentCreateValidationAndNormalization(t *testing.T) {
	repository := &commentRepositoryStub{}
	svc := NewCommentService(repository)
	comment, err := svc.Create(context.Background(), 1, 2, "  useful comment  ")
	if err != nil {
		t.Fatal(err)
	}
	if comment.Body != "useful comment" || repository.body != "useful comment" {
		t.Fatalf("body was not normalized: comment=%q repository=%q", comment.Body, repository.body)
	}
	for _, body := range []string{" \n\t ", strings.Repeat("a", MaxCommentBodyBytes+1)} {
		if _, err = svc.Create(context.Background(), 1, 2, body); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("body length %d: error = %v, want validation", len(body), err)
		}
	}
}

func TestCommentListPaginationAndAccessError(t *testing.T) {
	repository := &commentRepositoryStub{}
	svc := NewCommentService(repository)
	if _, err := svc.List(context.Background(), 1, 2, 0, 0); err != nil {
		t.Fatal(err)
	}
	if repository.page != 1 || repository.pageSize != DefaultPageSize {
		t.Fatalf("defaults = %d/%d", repository.page, repository.pageSize)
	}
	if _, err := svc.List(context.Background(), 1, 2, 1, MaxPageSize+1); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("pagination error = %v, want validation", err)
	}
	repository.err = domain.ErrForbidden
	if _, err := svc.List(context.Background(), 1, 2, 1, 20); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("access error = %v, want forbidden", err)
	}
}
