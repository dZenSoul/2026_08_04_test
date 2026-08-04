package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/service"
)

type ReportEndpoints struct{ Collection http.Handler }

type reportHandler struct{ service *service.ReportService }

type reportPeriodResponse struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Timezone string    `json:"timezone"`
}

type reportResponse struct {
	Items  any                   `json:"items"`
	Period *reportPeriodResponse `json:"period,omitempty"`
}

type teamActivityResponse struct {
	TeamID         uint64 `json:"team_id"`
	TeamName       string `json:"team_name"`
	MemberCount    uint64 `json:"member_count"`
	CompletedTasks uint64 `json:"completed_tasks"`
}

type topCreatorResponse struct {
	TeamID    uint64 `json:"team_id"`
	TeamName  string `json:"team_name"`
	UserID    uint64 `json:"user_id"`
	UserName  string `json:"user_name"`
	TaskCount uint64 `json:"task_count"`
	Rank      uint64 `json:"rank"`
}

type assigneeIntegrityResponse struct {
	TaskID     uint64 `json:"task_id"`
	TeamID     uint64 `json:"team_id"`
	AssigneeID uint64 `json:"assignee_id"`
	Title      string `json:"title"`
}

func NewReportEndpoints(s *service.ReportService) ReportEndpoints {
	return ReportEndpoints{Collection: http.HandlerFunc((&reportHandler{service: s}).collection)}
}

func (h *reportHandler) collection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	actor, ok := actorID(w, r)
	if !ok {
		return
	}
	switch r.URL.Path {
	case "/api/v1/reports/teams":
		h.teamActivity(w, r, actor)
	case "/api/v1/reports/top-creators":
		h.topCreators(w, r, actor)
	case "/api/v1/reports/assignee-integrity":
		h.assigneeIntegrity(w, r, actor)
	default:
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
	}
}

func (h *reportHandler) teamActivity(w http.ResponseWriter, r *http.Request, actor uint64) {
	var asOf time.Time
	var err error
	if raw := r.URL.Query().Get("as_of"); raw != "" {
		asOf, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			WriteDomainError(w, fmt.Errorf("%w: as_of must have RFC3339 format", domain.ErrValidation))
			return
		}
	}
	items, period, err := h.service.TeamActivity(r.Context(), actor, asOf, r.URL.Query().Get("timezone"))
	if err != nil {
		WriteDomainError(w, err)
		return
	}
	responseItems := make([]teamActivityResponse, 0, len(items))
	for _, item := range items {
		responseItems = append(responseItems, teamActivityResponse{item.TeamID, item.TeamName, item.MemberCount, item.CompletedTasks})
	}
	WriteSuccess(w, http.StatusOK, reportResponse{Items: responseItems, Period: periodResponse(period)})
}

func (h *reportHandler) topCreators(w http.ResponseWriter, r *http.Request, actor uint64) {
	raw := r.URL.Query().Get("month")
	monthStart, err := time.Parse("2006-01", raw)
	if err != nil {
		WriteDomainError(w, fmt.Errorf("%w: month must have YYYY-MM format", domain.ErrValidation))
		return
	}
	items, period, err := h.service.TopCreators(r.Context(), actor, monthStart.Year(), monthStart.Month(), r.URL.Query().Get("timezone"))
	if err != nil {
		WriteDomainError(w, err)
		return
	}
	responseItems := make([]topCreatorResponse, 0, len(items))
	for _, item := range items {
		responseItems = append(responseItems, topCreatorResponse{item.TeamID, item.TeamName, item.UserID, item.UserName, item.TaskCount, item.Rank})
	}
	WriteSuccess(w, http.StatusOK, reportResponse{Items: responseItems, Period: periodResponse(period)})
}

func (h *reportHandler) assigneeIntegrity(w http.ResponseWriter, r *http.Request, actor uint64) {
	teamID, err := strconv.ParseUint(r.URL.Query().Get("team_id"), 10, 64)
	if err != nil || teamID == 0 {
		WriteDomainError(w, fmt.Errorf("%w: team_id is required", domain.ErrValidation))
		return
	}
	items, err := h.service.AssigneeIntegrity(r.Context(), actor, teamID)
	if err != nil {
		WriteDomainError(w, err)
		return
	}
	responseItems := make([]assigneeIntegrityResponse, 0, len(items))
	for _, item := range items {
		responseItems = append(responseItems, assigneeIntegrityResponse{item.TaskID, item.TeamID, item.AssigneeID, item.Title})
	}
	WriteSuccess(w, http.StatusOK, reportResponse{Items: responseItems})
}

func periodResponse(period domain.ReportPeriod) *reportPeriodResponse {
	return &reportPeriodResponse{From: period.From, To: period.To, Timezone: period.Timezone}
}
