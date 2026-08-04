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

type handlerReportRepository struct{}

func (*handlerReportRepository) TeamActivity(context.Context, uint64, time.Time, time.Time) ([]domain.TeamActivityReport, error) {
	return []domain.TeamActivityReport{{TeamID: 7, TeamName: "Команда", MemberCount: 2}}, nil
}
func (*handlerReportRepository) TopCreators(context.Context, uint64, time.Time, time.Time) ([]domain.TopCreatorReport, error) {
	return []domain.TopCreatorReport{{TeamID: 7, UserID: 3, TaskCount: 4, Rank: 1}}, nil
}
func (*handlerReportRepository) AssigneeIntegrity(context.Context, uint64, uint64) ([]domain.AssigneeIntegrityReport, error) {
	return []domain.AssigneeIntegrityReport{}, nil
}

func reportRequest(method, target string, authenticated bool) *http.Request {
	request := httptest.NewRequest(method, target, nil)
	if authenticated {
		request = request.WithContext(authctx.WithUserID(request.Context(), 1))
	}
	return request
}

func TestReportEndpoints(t *testing.T) {
	endpoints := NewReportEndpoints(service.NewReportService(&handlerReportRepository{}))
	router := NewRouterWithReportEndpoints(AuthEndpoints{}, TeamEndpoints{}, TaskEndpoints{}, endpoints)
	tests := []struct {
		name   string
		target string
		status int
		body   string
	}{
		{"team activity", "/api/v1/reports/teams?as_of=2026-08-04T12:00:00Z&timezone=Europe/Moscow", http.StatusOK, `"member_count":2`},
		{"top creators", "/api/v1/reports/top-creators?month=2026-07&timezone=UTC", http.StatusOK, `"rank":1`},
		{"integrity", "/api/v1/reports/assignee-integrity?team_id=7", http.StatusOK, `"items":[]`},
		{"invalid month", "/api/v1/reports/top-creators?month=July", http.StatusBadRequest, `"code":"validation_error"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, reportRequest(http.MethodGet, test.target, true))
			if recorder.Code != test.status || !strings.Contains(recorder.Body.String(), test.body) {
				t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestReportEndpointRequiresAuthenticatedContext(t *testing.T) {
	endpoints := NewReportEndpoints(service.NewReportService(&handlerReportRepository{}))
	recorder := httptest.NewRecorder()
	endpoints.Collection.ServeHTTP(recorder, reportRequest(http.MethodGet, "/api/v1/reports/teams", false))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}
