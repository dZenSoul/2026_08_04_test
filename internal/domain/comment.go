package domain

import "time"

type TaskComment struct {
	ID        uint64
	TaskID    uint64
	UserID    uint64
	Body      string
	CreatedAt time.Time
}

type CommentPage struct {
	Items    []TaskComment
	Page     int
	PageSize int
	Total    uint64
}
