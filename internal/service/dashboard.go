package service

import (
	"context"
	"fmt"
	"time"

	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/model"
)

type DashboardStats struct {
	TotalJobs      int64                    `json:"totalJobs"`
	EnabledJobs    int64                    `json:"enabledJobs"`
	RunningCount   int                      `json:"runningCount"`
	Executions24h  int64                    `json:"executions24h"`
	Succeeded24h   int64                    `json:"succeeded24h"`
	Failed24h      int64                    `json:"failed24h"`
	SuccessRate24h string                   `json:"successRate24h"`
	RunningJobs    []model.LogViewDTO       `json:"runningJobs"`
	UpcomingJobs   []model.JobDefinitionDTO `json:"upcomingJobs"`
	RecentFailures []model.LogViewDTO       `json:"recentFailures"`
}

type DashboardService struct {
	queries  *db.Queries
	registry *engine.Registry
}

func NewDashboardService(queries *db.Queries, registry *engine.Registry) *DashboardService {
	return &DashboardService{queries: queries, registry: registry}
}

func (s *DashboardService) GetStats(ctx context.Context) (DashboardStats, error) {
	totalJobs, err := s.queries.CountJobs(ctx)
	if err != nil {
		return DashboardStats{}, err
	}
	enabledJobs, err := s.queries.CountEnabledJobs(ctx)
	if err != nil {
		return DashboardStats{}, err
	}
	runningCount := 0
	if s.registry != nil {
		runningCount = s.registry.RunningCount()
	}

	since24h := time.Now().UTC().Add(-24 * time.Hour)
	executions24h, err := s.queries.CountExecutionsAfter(ctx, since24h)
	if err != nil {
		return DashboardStats{}, err
	}
	succeeded24h, err := s.queries.CountExecutionsByStatusAfter(ctx, db.CountExecutionsByStatusAfterParams{
		Status:    "SUCCEEDED",
		StartedAt: since24h,
	})
	if err != nil {
		return DashboardStats{}, err
	}
	failed24h, err := s.queries.CountFailedExecutionsAfter(ctx, since24h)
	if err != nil {
		return DashboardStats{}, err
	}

	rate := "--"
	if terminal := succeeded24h + failed24h; terminal > 0 {
		rate = fmt.Sprintf("%.1f%%", float64(succeeded24h)*100.0/float64(terminal))
	}

	upcomingRows, err := s.queries.ListTop5UpcomingJobs(ctx)
	if err != nil {
		return DashboardStats{}, err
	}
	upcoming := make([]model.JobDefinitionDTO, 0, len(upcomingRows))
	for _, j := range upcomingRows {
		upcoming = append(upcoming, model.JobToDTO(j))
	}

	allJobs, err := s.queries.ListJobsOrderByGroupName(ctx)
	if err != nil {
		return DashboardStats{}, err
	}
	jobsByID := make(map[string]db.JobDefinition, len(allJobs))
	for _, j := range allJobs {
		jobsByID[j.ID] = j
	}

	runningRows, err := s.queries.ListExecutionsFiltered(ctx, db.ListExecutionsFilteredParams{
		Status:    model.PgText("RUNNING"),
		LimitVal:  20,
		OffsetVal: 0,
	})
	if err != nil {
		return DashboardStats{}, err
	}
	runningJobs := make([]model.LogViewDTO, 0, len(runningRows))
	for _, e := range runningRows {
		j, ok := jobsByID[e.JobID]
		runningJobs = append(runningJobs, toLogView(e, j, ok))
	}
	if len(runningJobs) > runningCount {
		runningCount = len(runningJobs)
	}

	failureRows, err := s.queries.ListTop10RecentFailures(ctx)
	if err != nil {
		return DashboardStats{}, err
	}
	failures := make([]model.LogViewDTO, 0, len(failureRows))
	for _, e := range failureRows {
		j, ok := jobsByID[e.JobID]
		failures = append(failures, toLogView(e, j, ok))
	}

	return DashboardStats{
		TotalJobs:      totalJobs,
		EnabledJobs:    enabledJobs,
		RunningCount:   runningCount,
		Executions24h:  executions24h,
		Succeeded24h:   succeeded24h,
		Failed24h:      failed24h,
		SuccessRate24h: rate,
		RunningJobs:    runningJobs,
		UpcomingJobs:   upcoming,
		RecentFailures: failures,
	}, nil
}
