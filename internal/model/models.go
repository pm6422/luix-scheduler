package model

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pm6422/luix-scheduler/internal/db"
)

// JobDefinitionDTO matches the exact camelCase JSON expected by luix-scheduler-ui.
type JobDefinitionDTO struct {
	ID                  string     `json:"id"`
	ProjectGroup        string     `json:"projectGroup"`
	Name                string     `json:"name"`
	Enabled             bool       `json:"enabled"`
	ScheduleType        string     `json:"scheduleType"`
	CronExpr            *string    `json:"cronExpr"`
	IntervalSec         *int32     `json:"intervalSec"`
	Timezone            string     `json:"timezone"`
	ExecutorType        string     `json:"executorType"`
	TargetConfig        string     `json:"targetConfig"`
	CredentialID        *string    `json:"credentialId"`
	ExecutionMode       string     `json:"executionMode"`
	TimeoutSec          int32      `json:"timeoutSec"`
	MaxRetries          int32      `json:"maxRetries"`
	RetryBackoffSec     int32      `json:"retryBackoffSec"`
	ConcurrencyPolicy   string     `json:"concurrencyPolicy"`
	ConsecutiveFailures int32      `json:"consecutiveFailures"`
	LastRunAt           *time.Time `json:"lastRunAt"`
	NextRunAt           *time.Time `json:"nextRunAt"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

func JobToDTO(j db.JobDefinition) JobDefinitionDTO {
	return JobDefinitionDTO{
		ID:                  j.ID,
		ProjectGroup:        j.ProjectGroup,
		Name:                j.Name,
		Enabled:             j.Enabled,
		ScheduleType:        j.ScheduleType,
		CronExpr:            PgTextPtr(j.CronExpr),
		IntervalSec:         j.IntervalSec,
		Timezone:            j.Timezone,
		ExecutorType:        j.ExecutorType,
		TargetConfig:        j.TargetConfig,
		CredentialID:        PgTextPtr(j.CredentialID),
		ExecutionMode:       j.ExecutionMode,
		TimeoutSec:          j.TimeoutSec,
		MaxRetries:          j.MaxRetries,
		RetryBackoffSec:     j.RetryBackoffSec,
		ConcurrencyPolicy:   j.ConcurrencyPolicy,
		ConsecutiveFailures: j.ConsecutiveFailures,
		LastRunAt:           j.LastRunAt,
		NextRunAt:           j.NextRunAt,
		CreatedAt:           j.CreatedAt,
		UpdatedAt:           j.UpdatedAt,
	}
}

// JobExecutionDTO matches the exact camelCase JSON expected by luix-scheduler-ui.
type JobExecutionDTO struct {
	ID              string     `json:"id"`
	JobID           string     `json:"jobId"`
	TriggerType     string     `json:"triggerType"`
	Status          string     `json:"status"`
	Attempt         int32      `json:"attempt"`
	HttpStatus      *int32     `json:"httpStatus"`
	ResponseSnippet *string    `json:"responseSnippet"`
	ErrorMessage    *string    `json:"errorMessage"`
	StartedAt       time.Time  `json:"startedAt"`
	FinishedAt      *time.Time `json:"finishedAt"`
	DurationMs      *int64     `json:"durationMs"`
}

func ExecutionToDTO(e db.JobExecution) JobExecutionDTO {
	return JobExecutionDTO{
		ID:              e.ID,
		JobID:           e.JobID,
		TriggerType:     e.TriggerType,
		Status:          e.Status,
		Attempt:         e.Attempt,
		HttpStatus:      e.HttpStatus,
		ResponseSnippet: e.ResponseSnippet,
		ErrorMessage:    e.ErrorMessage,
		StartedAt:       e.StartedAt,
		FinishedAt:      e.FinishedAt,
		DurationMs:      e.DurationMs,
	}
}

// LogViewDTO is an execution with the details of its job.
type LogViewDTO struct {
	Execution    JobExecutionDTO `json:"execution"`
	JobName      string          `json:"jobName"`
	ProjectGroup string          `json:"projectGroup"`
	ExecutorType *string         `json:"executorType"`
}

// JobViewDTO is a job as shown in the job list.
type JobViewDTO struct {
	Job             JobDefinitionDTO `json:"job"`
	TargetSummary   string           `json:"targetSummary"`
	ScheduleSummary string           `json:"scheduleSummary"`
	CredentialName  *string          `json:"credentialName"`
	Running         bool             `json:"running"`
	Scheduled       bool             `json:"scheduled"`
}

// PageResult is one page of a list; Number starts at 0.
type PageResult[T any] struct {
	Content       []T   `json:"content"`
	Number        int   `json:"number"`
	Size          int   `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
	HasPrevious   bool  `json:"hasPrevious"`
	HasNext       bool  `json:"hasNext"`
}

func NewPageResult[T any](content []T, page, size int, total int64) PageResult[T] {
	if content == nil {
		content = make([]T, 0)
	}
	totalPages := 0
	if size > 0 && total > 0 {
		totalPages = int((total + int64(size) - 1) / int64(size))
	}
	return PageResult[T]{
		Content:       content,
		Number:        page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		HasPrevious:   page > 0,
		HasNext:       page+1 < totalPages,
	}
}

func PgText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: s, Valid: true}
}

func PgTextFromPtr(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func PgTextPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func PgTextString(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

func StrPtr(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func StrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
