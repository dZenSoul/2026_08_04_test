package service

import (
	"context"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

type reportRepositoryStub struct {
	from time.Time
	to   time.Time
}

func (r *reportRepositoryStub) TeamActivity(_ context.Context, _ uint64, from, to time.Time) ([]domain.TeamActivityReport, error) {
	r.from, r.to = from, to
	return []domain.TeamActivityReport{}, nil
}
func (r *reportRepositoryStub) TopCreators(_ context.Context, _ uint64, from, to time.Time) ([]domain.TopCreatorReport, error) {
	r.from, r.to = from, to
	return []domain.TopCreatorReport{}, nil
}
func (*reportRepositoryStub) AssigneeIntegrity(context.Context, uint64, uint64) ([]domain.AssigneeIntegrityReport, error) {
	return []domain.AssigneeIntegrityReport{}, nil
}

func TestTeamActivityUsesSevenLocalCalendarDays(t *testing.T) {
	repository := &reportRepositoryStub{}
	service := NewReportService(repository)
	asOf := time.Date(2026, time.April, 2, 12, 0, 0, 0, time.FixedZone("input", 2*60*60))
	_, period, err := service.TeamActivity(context.Background(), 1, asOf, "Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	wantFrom := time.Date(2026, time.March, 26, 11, 0, 0, 0, time.UTC)
	wantTo := time.Date(2026, time.April, 2, 10, 0, 0, 0, time.UTC)
	if !period.From.Equal(wantFrom) || !period.To.Equal(wantTo) {
		t.Fatalf("period = [%s, %s), want [%s, %s)", period.From, period.To, wantFrom, wantTo)
	}
	if !repository.from.Equal(period.From) || !repository.to.Equal(period.To) {
		t.Fatal("service did not pass calculated boundaries to repository")
	}
}

func TestTopCreatorsUsesCalendarMonthInTimezone(t *testing.T) {
	repository := &reportRepositoryStub{}
	service := NewReportService(repository)
	_, period, err := service.TopCreators(context.Background(), 1, 2026, time.March, "Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	wantFrom := time.Date(2026, time.February, 28, 23, 0, 0, 0, time.UTC)
	wantTo := time.Date(2026, time.March, 31, 22, 0, 0, 0, time.UTC)
	if !period.From.Equal(wantFrom) || !period.To.Equal(wantTo) {
		t.Fatalf("period = [%s, %s), want [%s, %s)", period.From, period.To, wantFrom, wantTo)
	}
}

func TestReportServiceRejectsInvalidInputs(t *testing.T) {
	service := NewReportService(&reportRepositoryStub{})
	if _, _, err := service.TeamActivity(context.Background(), 1, time.Now(), "No/Such_Zone"); err == nil {
		t.Fatal("invalid timezone accepted")
	}
	if _, _, err := service.TopCreators(context.Background(), 1, 2026, 0, "UTC"); err == nil {
		t.Fatal("invalid month accepted")
	}
	if _, err := service.AssigneeIntegrity(context.Background(), 1, 0); err == nil {
		t.Fatal("zero team ID accepted")
	}
	if result, err := service.AssigneeIntegrity(context.Background(), 1, 2); err != nil || len(result) != 0 {
		t.Fatalf("AssigneeIntegrity() = %+v, %v", result, err)
	}
}

func TestDocumentedTimezonesForPeriodicReports(t *testing.T) {
	for _, timezone := range []string{"Europe/Moscow", "UTC"} {
		t.Run(timezone, func(t *testing.T) {
			repository := &reportRepositoryStub{}
			service := NewReportService(repository)
			_, activityPeriod, err := service.TeamActivity(context.Background(), 1, time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC), timezone)
			if err != nil || !activityPeriod.From.Before(activityPeriod.To) || activityPeriod.Timezone != timezone {
				t.Fatalf("activity period = %+v, err=%v", activityPeriod, err)
			}
			_, creatorsPeriod, err := service.TopCreators(context.Background(), 1, 2026, time.August, timezone)
			if err != nil || !creatorsPeriod.From.Before(creatorsPeriod.To) || creatorsPeriod.Timezone != timezone {
				t.Fatalf("top creators period = %+v, err=%v", creatorsPeriod, err)
			}
		})
	}
}
