package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/taskcache"
	redislib "github.com/redis/go-redis/v9"
)

const taskListKeyVersion = "v1"

type taskPageEnvelope struct {
	Schema int             `json:"schema"`
	Page   domain.TaskPage `json:"page"`
}

type TaskListCache struct {
	client  *redislib.Client
	timeout time.Duration
}

func NewTaskListCache(client *Client, timeout time.Duration) *TaskListCache {
	return &TaskListCache{client: client.Raw(), timeout: timeout}
}

func (c *TaskListCache) operationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.timeout)
}

func teamGenerationKey(teamID uint64) string {
	return fmt.Sprintf("task-list:%s:team:%d:generation", taskListKeyVersion, teamID)
}

func taskListKey(filter domain.TaskFilter, generation string) string {
	status, assignee := "all", "all"
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	if filter.AssigneeID != nil {
		assignee = strconv.FormatUint(*filter.AssigneeID, 10)
	}
	return fmt.Sprintf("task-list:%s:team:%d:g:%s:status:%s:assignee:%s:sort:created_at-desc,id-desc:page:%d:size:%d",
		taskListKeyVersion, filter.TeamID, generation, status, assignee, filter.Page, filter.PageSize)
}

func (c *TaskListCache) generation(ctx context.Context, teamID uint64) (string, error) {
	generation, err := c.client.Get(ctx, teamGenerationKey(teamID)).Result()
	if err == redislib.Nil {
		return "0", nil
	}
	return generation, err
}

func (c *TaskListCache) Get(ctx context.Context, filter domain.TaskFilter) (domain.TaskPage, string, error) {
	ctx, cancel := c.operationContext(ctx)
	defer cancel()
	generation, err := c.generation(ctx, filter.TeamID)
	if err != nil {
		return domain.TaskPage{}, "", fmt.Errorf("read task cache generation: %w", err)
	}
	data, err := c.client.Get(ctx, taskListKey(filter, generation)).Bytes()
	if err == redislib.Nil {
		return domain.TaskPage{}, generation, taskcache.ErrMiss
	}
	if err != nil {
		return domain.TaskPage{}, generation, fmt.Errorf("read task list cache: %w", err)
	}
	var envelope taskPageEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.Schema != 1 {
		if err == nil {
			err = fmt.Errorf("unsupported schema %d", envelope.Schema)
		}
		return domain.TaskPage{}, generation, fmt.Errorf("decode task list cache: %w", err)
	}
	return envelope.Page, generation, nil
}

func (c *TaskListCache) Set(ctx context.Context, filter domain.TaskFilter, generation string, page domain.TaskPage, ttl time.Duration) error {
	data, err := json.Marshal(taskPageEnvelope{Schema: 1, Page: page})
	if err != nil {
		return fmt.Errorf("encode task list cache: %w", err)
	}
	ctx, cancel := c.operationContext(ctx)
	defer cancel()
	if err := c.client.Set(ctx, taskListKey(filter, generation), data, ttl).Err(); err != nil {
		return fmt.Errorf("write task list cache: %w", err)
	}
	return nil
}

func (c *TaskListCache) InvalidateTeam(ctx context.Context, teamID uint64) error {
	ctx, cancel := c.operationContext(ctx)
	defer cancel()
	if err := c.client.Incr(ctx, teamGenerationKey(teamID)).Err(); err != nil {
		return fmt.Errorf("invalidate task list cache: %w", err)
	}
	return nil
}

var _ taskcache.Cache = (*TaskListCache)(nil)
