package service

import (
	"context"
	"fmt"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/repository"
)

type ReportService struct{ reports repository.ReportRepository }

func NewReportService(reports repository.ReportRepository) *ReportService {
	return &ReportService{reports: reports}
}

func loadTimezone(name string) (*time.Location, string, error) {
	if name == "" {
		name = "UTC"
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, "", fmt.Errorf("%w: unknown timezone", domain.ErrValidation)
	}
	return location, name, nil
}

func (s *ReportService) TeamActivity(ctx context.Context, actorID uint64, asOf time.Time, timezone string) ([]domain.TeamActivityReport, domain.ReportPeriod, error) {
	location, timezone, err := loadTimezone(timezone)
	if err != nil {
		return nil, domain.ReportPeriod{}, err
	}
	if asOf.IsZero() {
		asOf = time.Now()
	}
	to := asOf.In(location)
	from := to.AddDate(0, 0, -7)
	period := domain.ReportPeriod{From: from.UTC(), To: to.UTC(), Timezone: timezone}
	items, err := s.reports.TeamActivity(ctx, actorID, period.From, period.To)
	return items, period, err
}

func (s *ReportService) TopCreators(ctx context.Context, actorID uint64, year int, month time.Month, timezone string) ([]domain.TopCreatorReport, domain.ReportPeriod, error) {
	location, timezone, err := loadTimezone(timezone)
	if err != nil || year < 1 || month < time.January || month > time.December {
		if err != nil {
			return nil, domain.ReportPeriod{}, err
		}
		return nil, domain.ReportPeriod{}, fmt.Errorf("%w: month must have YYYY-MM format", domain.ErrValidation)
	}
	from := time.Date(year, month, 1, 0, 0, 0, 0, location)
	to := from.AddDate(0, 1, 0)
	period := domain.ReportPeriod{From: from.UTC(), To: to.UTC(), Timezone: timezone}
	items, err := s.reports.TopCreators(ctx, actorID, period.From, period.To)
	return items, period, err
}

func (s *ReportService) AssigneeIntegrity(ctx context.Context, actorID, teamID uint64) ([]domain.AssigneeIntegrityReport, error) {
	if teamID == 0 {
		return nil, fmt.Errorf("%w: team_id is required", domain.ErrValidation)
	}
	return s.reports.AssigneeIntegrity(ctx, actorID, teamID)
}
