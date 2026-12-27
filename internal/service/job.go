package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/id"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/model"
)

const htmlDatetimeFormat = "2006-01-02T15:04"

// JobForm is the job editor payload; keep it in sync with luix-scheduler-ui/src/lib/api.ts.
type JobForm struct {
	ID                 string                   `json:"id"`
	ProjectGroup       string                   `json:"projectGroup"`
	Name               string                   `json:"name"`
	Enabled            *bool                    `json:"enabled"`
	ScheduleType       string                   `json:"scheduleType"`
	CronExpr           string                   `json:"cronExpr"`
	IntervalSec        *int32                   `json:"intervalSec"`
	OnceRunAt          string                   `json:"onceRunAt"`
	Timezone           string                   `json:"timezone"`
	ExecutorType       string                   `json:"executorType"`
	HTTPURL            string                   `json:"httpUrl"`
	HTTPMethod         string                   `json:"httpMethod"`
	HTTPHeadersText    string                   `json:"httpHeadersText"`
	HTTPBody           string                   `json:"httpBody"`
	HTTPExpectedStatus string                   `json:"httpExpectedStatus"`
	SSHHost            string                   `json:"sshHost"`
	SSHPort            *int                     `json:"sshPort"`
	SSHWorkingDir      string                   `json:"sshWorkingDir"`
	SSHCommandMode     string                   `json:"sshCommandMode"`
	SSHCommand         string                   `json:"sshCommand"`
	SSHEnv             []executor.SSHEnvBinding `json:"sshEnv,omitempty"`
	CredentialID       *string                  `json:"credentialId"`
	ExecutionMode      string                   `json:"executionMode"`
	TimeoutSec         int32                    `json:"timeoutSec"`
	MaxRetries         int32                    `json:"maxRetries"`
	RetryBackoffSec    int32                    `json:"retryBackoffSec"`
	ConcurrencyPolicy  string                   `json:"concurrencyPolicy"`
}

type JobService struct {
	queries       *db.Queries
	registry      *engine.Registry
	sshTimeoutSec int
}

// NewJobService creates the service; sshTimeoutSec is the longest timeout an SSH job may have.
func NewJobService(queries *db.Queries, registry *engine.Registry, sshTimeoutSec int) *JobService {
	return &JobService{queries: queries, registry: registry, sshTimeoutSec: sshTimeoutSec}
}

func (s *JobService) ListJobs(ctx context.Context, projectGroup, keyword string) ([]model.JobViewDTO, error) {
	creds, err := s.queries.ListCredentialsOrderByName(ctx)
	if err != nil {
		return nil, err
	}
	credNames := make(map[string]string, len(creds))
	for _, c := range creds {
		credNames[c.ID] = c.Name
	}

	jobs, err := s.queries.ListJobsOrderByGroupName(ctx)
	if err != nil {
		return nil, err
	}

	groupFilter := strings.TrimSpace(projectGroup)
	kw := strings.ToLower(strings.TrimSpace(keyword))

	out := make([]model.JobViewDTO, 0, len(jobs))
	for _, j := range jobs {
		if groupFilter != "" && j.ProjectGroup != groupFilter {
			continue
		}
		if kw != "" {
			if !strings.Contains(strings.ToLower(j.Name), kw) &&
				!strings.Contains(strings.ToLower(j.ProjectGroup), kw) &&
				!strings.Contains(strings.ToLower(j.TargetConfig), kw) {
				continue
			}
		}
		out = append(out, s.toJobView(j, credNames))
	}
	return out, nil
}

func (s *JobService) GetJobView(ctx context.Context, jobID string) (model.JobViewDTO, error) {
	job, err := s.GetByID(ctx, jobID)
	if err != nil {
		return model.JobViewDTO{}, err
	}
	creds, err := s.queries.ListCredentialsOrderByName(ctx)
	if err != nil {
		return model.JobViewDTO{}, err
	}
	credNames := make(map[string]string, len(creds))
	for _, c := range creds {
		credNames[c.ID] = c.Name
	}
	return s.toJobView(job, credNames), nil
}

func (s *JobService) ListProjectGroups(ctx context.Context) ([]string, error) {
	groups, err := s.queries.ListDistinctProjectGroups(ctx)
	if err != nil {
		return nil, err
	}
	if groups == nil {
		return make([]string, 0), nil
	}
	return groups, nil
}

func (s *JobService) GetByID(ctx context.Context, jobID string) (db.JobDefinition, error) {
	job, err := s.queries.GetJobByID(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.JobDefinition{}, BadRequest(fmt.Sprintf("Job not found: %s", jobID))
	}
	return job, err
}

func (s *JobService) ToEditForm(ctx context.Context, jobID string) (JobForm, error) {
	job, err := s.GetByID(ctx, jobID)
	if err != nil {
		return JobForm{}, err
	}
	isSSH := job.ExecutorType == "SSH_SHELL"
	var httpCfg executor.HTTPTargetConfig
	var sshCfg executor.SSHTargetConfig
	if isSSH {
		_ = json.Unmarshal([]byte(job.TargetConfig), &sshCfg)
	} else {
		_ = json.Unmarshal([]byte(job.TargetConfig), &httpCfg)
	}

	onceRunAt := ""
	if job.ScheduleType == "ONCE" && job.NextRunAt != nil {
		if loc, err := engine.ParseZone(job.Timezone); err == nil {
			onceRunAt = job.NextRunAt.In(loc).Format(htmlDatetimeFormat)
		}
	}

	interval := int32(60)
	if job.IntervalSec != nil {
		interval = *job.IntervalSec
	}
	httpMethod := httpCfg.Method
	if strings.TrimSpace(httpMethod) == "" {
		httpMethod = "POST"
	}
	sshPort := sshCfg.Port
	if sshPort <= 0 {
		sshPort = 22
	}
	sshMode := "COMMAND"
	if sshCfg.IsScriptMode() {
		sshMode = "SCRIPT"
	}
	sshEnv := sshCfg.Env
	if sshEnv == nil {
		sshEnv = []executor.SSHEnvBinding{}
	}
	enabled := job.Enabled

	return JobForm{
		ID:                 job.ID,
		ProjectGroup:       job.ProjectGroup,
		Name:               job.Name,
		Enabled:            &enabled,
		ScheduleType:       job.ScheduleType,
		CronExpr:           model.PgTextString(job.CronExpr),
		IntervalSec:        &interval,
		OnceRunAt:          onceRunAt,
		Timezone:           job.Timezone,
		ExecutorType:       job.ExecutorType,
		HTTPURL:            httpCfg.URL,
		HTTPMethod:         httpMethod,
		HTTPHeadersText:    formatHeaders(httpCfg.Headers),
		HTTPBody:           model.StrVal(httpCfg.Body),
		HTTPExpectedStatus: model.StrVal(httpCfg.ExpectedStatus),
		SSHHost:            sshCfg.Host,
		SSHPort:            &sshPort,
		SSHWorkingDir:      model.StrVal(sshCfg.WorkingDir),
		SSHCommandMode:     sshMode,
		SSHCommand:         sshCfg.Command,
		SSHEnv:             sshEnv,
		CredentialID:       model.PgTextPtr(job.CredentialID),
		ExecutionMode:      job.ExecutionMode,
		TimeoutSec:         job.TimeoutSec,
		MaxRetries:         job.MaxRetries,
		RetryBackoffSec:    job.RetryBackoffSec,
		ConcurrencyPolicy:  job.ConcurrencyPolicy,
	}, nil
}

func (s *JobService) Create(ctx context.Context, form JobForm) (db.JobDefinition, error) {
	now := time.Now().UTC()
	job := db.JobDefinition{
		ID:        id.NextIDString(),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.applyForm(ctx, &job, form); err != nil {
		return db.JobDefinition{}, err
	}
	saved, err := s.createJob(ctx, job)
	if err != nil {
		return db.JobDefinition{}, err
	}
	if err := s.reschedule(ctx, saved.ID); err != nil {
		return db.JobDefinition{}, err
	}
	return s.GetByID(ctx, saved.ID)
}

func (s *JobService) Update(ctx context.Context, jobID string, form JobForm) (db.JobDefinition, error) {
	existing, err := s.GetByID(ctx, jobID)
	if err != nil {
		return db.JobDefinition{}, err
	}
	if err := s.applyForm(ctx, &existing, form); err != nil {
		return db.JobDefinition{}, err
	}
	existing.UpdatedAt = time.Now().UTC()
	saved, err := s.updateJob(ctx, existing)
	if err != nil {
		return db.JobDefinition{}, err
	}
	if err := s.reschedule(ctx, saved.ID); err != nil {
		return db.JobDefinition{}, err
	}
	return s.GetByID(ctx, saved.ID)
}

func (s *JobService) ToggleEnabled(ctx context.Context, jobID string) (model.JobViewDTO, error) {
	job, err := s.GetByID(ctx, jobID)
	if err != nil {
		return model.JobViewDTO{}, err
	}
	enable := !job.Enabled
	if enable && job.ScheduleType == "ONCE" && (job.NextRunAt == nil || !job.NextRunAt.After(time.Now())) {
		return model.JobViewDTO{}, BadRequest("The one-time trigger has already passed; edit the job and choose a new time")
	}
	if err := s.queries.SetJobEnabled(ctx, db.SetJobEnabledParams{ID: job.ID, Enabled: enable, UpdatedAt: time.Now().UTC()}); err != nil {
		return model.JobViewDTO{}, err
	}
	if err := s.reschedule(ctx, job.ID); err != nil {
		return model.JobViewDTO{}, err
	}
	return s.GetJobView(ctx, job.ID)
}

func (s *JobService) Delete(ctx context.Context, jobID string) error {
	if err := s.queries.DeleteJobByID(ctx, jobID); err != nil {
		return err
	}
	return s.reschedule(ctx, jobID)
}

// reschedule applies the saved job to the running scheduler.
func (s *JobService) reschedule(ctx context.Context, jobID string) error {
	if s.registry == nil {
		return nil
	}
	if err := s.registry.Reschedule(ctx, jobID); err != nil {
		slog.Error("Failed to update the schedule of a saved job.", "jobId", jobID, "err", err)
		return &AppError{Status: http.StatusInternalServerError, Code: "SCHEDULE_NOT_UPDATED", Message: "The change was saved, but the schedule could not be updated"}
	}
	return nil
}

func (s *JobService) TriggerNow(ctx context.Context, jobID string) (string, string, error) {
	job, err := s.GetByID(ctx, jobID)
	if err != nil {
		return "", "", err
	}
	if s.registry == nil {
		return "", "", errors.New("scheduler registry is not initialized")
	}
	runID := s.registry.TriggerNow(job.ID)
	return runID, job.Name, nil
}

func (s *JobService) applyForm(ctx context.Context, job *db.JobDefinition, form JobForm) error {
	if strings.TrimSpace(form.ProjectGroup) == "" {
		return BadRequest("Project group is required")
	}
	if strings.TrimSpace(form.Name) == "" {
		return BadRequest("Job name is required")
	}
	schedType := strings.ToUpper(strings.TrimSpace(form.ScheduleType))
	if schedType == "" {
		schedType = "CRON"
	}
	timezone := strings.TrimSpace(form.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	if err := engine.ValidateSchedule(schedType, form.CronExpr, form.IntervalSec, timezone); err != nil {
		return BadRequest(err.Error())
	}

	execType := strings.ToUpper(strings.TrimSpace(form.ExecutorType))
	if execType == "" {
		execType = "HTTP"
	}
	credID := ""
	if form.CredentialID != nil {
		credID = strings.TrimSpace(*form.CredentialID)
	}

	var targetJSON string
	execMode := strings.ToUpper(strings.TrimSpace(form.ExecutionMode))
	if execMode == "" {
		execMode = "SYNC"
	}

	if execType == "SSH_SHELL" {
		if credID == "" {
			return BadRequest("SSH credential is required for SSH_SHELL jobs")
		}
		if isSSH, err := s.isSSHCredential(ctx, credID); err != nil {
			return err
		} else if !isSSH {
			return BadRequest("SSH_SHELL requires an SSH_PRIVATE_KEY or SSH_PASSWORD credential")
		}
		if int(form.TimeoutSec) > s.sshTimeoutSec {
			return BadRequest(fmt.Sprintf("SSH jobs may run for at most %d seconds (SHELL_MAX_TIMEOUT_SEC)", s.sshTimeoutSec))
		}
		validatedEnv, err := s.validateSSHEnv(ctx, form.SSHEnv)
		if err != nil {
			return err
		}
		raw, err := buildSSHTargetJSON(form, validatedEnv)
		if err != nil {
			return err
		}
		targetJSON = raw
		execMode = "SYNC"
	} else {
		if credID != "" {
			if isSSH, err := s.isSSHCredential(ctx, credID); err != nil {
				return err
			} else if isSSH {
				return BadRequest("HTTP jobs cannot use an SSH credential")
			}
		}
		raw, err := s.buildHTTPTargetJSON(ctx, form)
		if err != nil {
			return err
		}
		targetJSON = raw
	}

	enabled := true
	if form.Enabled != nil {
		enabled = *form.Enabled
	}

	job.ProjectGroup = strings.TrimSpace(form.ProjectGroup)
	job.Name = strings.TrimSpace(form.Name)
	job.Enabled = enabled
	job.ScheduleType = schedType
	job.Timezone = timezone

	switch schedType {
	case "CRON":
		job.CronExpr = model.PgText(strings.TrimSpace(form.CronExpr))
		job.IntervalSec = nil
	case "FIXED_RATE":
		job.CronExpr = model.PgText("")
		job.IntervalSec = form.IntervalSec
	case "ONCE":
		job.CronExpr = model.PgText("")
		job.IntervalSec = nil
		if strings.TrimSpace(form.OnceRunAt) == "" {
			return BadRequest("One-time trigger date & time is required")
		}
		loc, err := engine.ParseZone(timezone)
		if err != nil {
			return BadRequest(err.Error())
		}
		parsed, err := time.ParseInLocation(htmlDatetimeFormat, strings.TrimSpace(form.OnceRunAt), loc)
		if err != nil {
			return BadRequest("Invalid one-time trigger date & time: " + form.OnceRunAt)
		}
		if enabled && !parsed.After(time.Now()) {
			return BadRequest("One-time trigger date & time must be in the future")
		}
		utc := parsed.UTC()
		job.NextRunAt = &utc
	}

	job.ExecutorType = execType
	job.TargetConfig = targetJSON
	job.CredentialID = model.PgText(credID)
	job.ExecutionMode = execMode

	timeout := form.TimeoutSec
	if timeout < 1 {
		timeout = 30
	}
	maxRetries := form.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	backoff := form.RetryBackoffSec
	if backoff < 1 {
		backoff = 5
	}
	concurrency := strings.ToUpper(strings.TrimSpace(form.ConcurrencyPolicy))
	if concurrency == "" {
		concurrency = "FORBID"
	}

	job.TimeoutSec = timeout
	job.MaxRetries = maxRetries
	job.RetryBackoffSec = backoff
	job.ConcurrencyPolicy = concurrency
	return nil
}

func (s *JobService) isSSHCredential(ctx context.Context, credID string) (bool, error) {
	cred, err := s.queries.GetCredentialByID(ctx, credID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, BadRequest("Credential not found: " + credID)
	}
	return cred.AuthType == "SSH_PRIVATE_KEY" || cred.AuthType == "SSH_PASSWORD", err
}

func (s *JobService) createJob(ctx context.Context, j db.JobDefinition) (db.JobDefinition, error) {
	return s.queries.CreateJob(ctx, db.CreateJobParams{
		ID:                  j.ID,
		ProjectGroup:        j.ProjectGroup,
		Name:                j.Name,
		Enabled:             j.Enabled,
		ScheduleType:        j.ScheduleType,
		CronExpr:            j.CronExpr,
		IntervalSec:         j.IntervalSec,
		Timezone:            j.Timezone,
		ExecutorType:        j.ExecutorType,
		TargetConfig:        j.TargetConfig,
		CredentialID:        j.CredentialID,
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
	})
}

func (s *JobService) updateJob(ctx context.Context, j db.JobDefinition) (db.JobDefinition, error) {
	return s.queries.UpdateJobConfig(ctx, db.UpdateJobConfigParams{
		ID:                j.ID,
		ProjectGroup:      j.ProjectGroup,
		Name:              j.Name,
		Enabled:           j.Enabled,
		ScheduleType:      j.ScheduleType,
		CronExpr:          j.CronExpr,
		IntervalSec:       j.IntervalSec,
		Timezone:          j.Timezone,
		ExecutorType:      j.ExecutorType,
		TargetConfig:      j.TargetConfig,
		CredentialID:      j.CredentialID,
		ExecutionMode:     j.ExecutionMode,
		TimeoutSec:        j.TimeoutSec,
		MaxRetries:        j.MaxRetries,
		RetryBackoffSec:   j.RetryBackoffSec,
		ConcurrencyPolicy: j.ConcurrencyPolicy,
		NextRunAt:         j.NextRunAt,
		UpdatedAt:         j.UpdatedAt,
	})
}

func (s *JobService) buildHTTPTargetJSON(ctx context.Context, form JobForm) (string, error) {
	rawURL := strings.TrimSpace(form.HTTPURL)
	if rawURL == "" {
		return "", BadRequest("Target URL is required")
	}
	u, err := url.Parse(executor.SanitizeTemplateURLForValidation(rawURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", BadRequest("Target URL must be a valid http:// or https:// URL")
	}
	method := strings.ToUpper(strings.TrimSpace(form.HTTPMethod))
	if method == "" {
		method = "POST"
	}
	headers, err := parseHeaders(form.HTTPHeadersText)
	if err != nil {
		return "", err
	}
	if _, err := executor.ParseExpectedStatus(form.HTTPExpectedStatus); err != nil {
		return "", BadRequest(err.Error())
	}
	cfg := executor.HTTPTargetConfig{
		URL:            rawURL,
		Method:         method,
		Headers:        headers,
		Body:           model.StrPtr(form.HTTPBody),
		ExpectedStatus: model.StrPtr(strings.TrimSpace(form.HTTPExpectedStatus)),
	}
	varNames := executor.ExtractHTTPTemplateVarNames(cfg)
	if len(varNames) > 0 {
		rows, err := s.queries.ListVariablesByNames(ctx, varNames)
		if err != nil {
			return "", err
		}
		found := make(map[string]string, len(rows))
		for _, row := range rows {
			found[row.Name] = row.ID
		}
		varIDs := make([]string, 0, len(varNames))
		for _, name := range varNames {
			vid, ok := found[name]
			if !ok {
				return "", BadRequest("Variable not found: " + name)
			}
			varIDs = append(varIDs, vid)
		}
		sort.Strings(varIDs)
		cfg.VariableIDs = varIDs
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (s *JobService) validateSSHEnv(ctx context.Context, raw []executor.SSHEnvBinding) ([]executor.SSHEnvBinding, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seenNames := make(map[string]struct{}, len(raw))
	out := make([]executor.SSHEnvBinding, 0, len(raw))
	for _, b := range raw {
		name := strings.TrimSpace(b.Name)
		if !executor.IsValidEnvName(name) {
			return nil, BadRequest(fmt.Sprintf("Invalid environment variable name '%s'", name))
		}
		if _, dup := seenNames[name]; dup {
			return nil, BadRequest(fmt.Sprintf("Duplicate environment variable '%s'", name))
		}
		seenNames[name] = struct{}{}

		src := strings.ToUpper(strings.TrimSpace(b.Source))
		switch src {
		case "VARIABLE":
			vid := strings.TrimSpace(b.VariableID)
			if vid == "" {
				return nil, BadRequest(fmt.Sprintf("Variable selection is required for '%s'", name))
			}
			if _, err := s.queries.GetVariableByID(ctx, vid); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil, BadRequest(fmt.Sprintf("Variable not found for '%s': %s", name, vid))
				}
				return nil, err
			}
			out = append(out, executor.SSHEnvBinding{
				Name:       name,
				Source:     "VARIABLE",
				VariableID: vid,
			})
		case "INLINE":
			if strings.ContainsRune(b.Value, '\x00') {
				return nil, BadRequest(fmt.Sprintf("Environment variable '%s' must not contain NUL bytes", name))
			}
			out = append(out, executor.SSHEnvBinding{
				Name:   name,
				Source: "INLINE",
				Value:  b.Value,
			})
		default:
			return nil, BadRequest(fmt.Sprintf("Unsupported environment variable source '%s' for '%s'", b.Source, name))
		}
	}
	return out, nil
}

func buildSSHTargetJSON(form JobForm, env []executor.SSHEnvBinding) (string, error) {
	host := strings.TrimSpace(form.SSHHost)
	if host == "" {
		return "", BadRequest("SSH host is required")
	}
	if strings.TrimSpace(form.SSHCommand) == "" {
		return "", BadRequest("SSH command is required")
	}
	port := 22
	if form.SSHPort != nil && *form.SSHPort > 0 && *form.SSHPort <= 65535 {
		port = *form.SSHPort
	}
	mode := "COMMAND"
	cmd := strings.TrimSpace(form.SSHCommand)
	if strings.EqualFold(form.SSHCommandMode, "SCRIPT") {
		mode = "SCRIPT"
		cmd = strings.ReplaceAll(strings.ReplaceAll(form.SSHCommand, "\r\n", "\n"), "\r", "\n")
	}
	cfg := executor.SSHTargetConfig{
		Host:        host,
		Port:        port,
		WorkingDir:  model.StrPtr(strings.TrimSpace(form.SSHWorkingDir)),
		CommandMode: mode,
		Command:     cmd,
		Env:         env,
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func parseHeaders(text string) (map[string]string, error) {
	headers := make(map[string]string)
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return headers, nil
	}
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &headers); err != nil {
			return nil, BadRequest("Invalid headers JSON: " + err.Error())
		}
		return headers, nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		idx := strings.IndexByte(l, ':')
		if idx <= 0 {
			return nil, BadRequest("Invalid header line (expected Key: Value): " + l)
		}
		headers[strings.TrimSpace(l[:idx])] = strings.TrimSpace(l[idx+1:])
	}
	return headers, nil
}

func formatHeaders(headers map[string]string) string {
	if len(headers) == 0 {
		return ""
	}
	lines := make([]string, 0, len(headers))
	for k, v := range headers {
		lines = append(lines, k+": "+v)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func (s *JobService) toJobView(job db.JobDefinition, credNames map[string]string) model.JobViewDTO {
	var targetSummary string
	if job.ExecutorType == "SSH_SHELL" {
		var ssh executor.SSHTargetConfig
		_ = json.Unmarshal([]byte(job.TargetConfig), &ssh)
		hostPart := ssh.Host
		if hostPart == "" {
			hostPart = "-"
		}
		if ssh.Port > 0 && ssh.Port != 22 {
			hostPart = fmt.Sprintf("%s:%d", hostPart, ssh.Port)
		}
		var cmdPreview string
		if ssh.IsScriptMode() && ssh.Command != "" {
			lineCount := strings.Count(ssh.Command, "\n") + 1
			if lineCount == 1 {
				cmdPreview = "Inline script (1 line)"
			} else {
				cmdPreview = fmt.Sprintf("Inline script (%d lines)", lineCount)
			}
		} else {
			firstLine := ssh.Command
			if idx := strings.IndexByte(firstLine, '\n'); idx >= 0 {
				firstLine = firstLine[:idx]
			}
			firstLine = strings.TrimSpace(firstLine)
			if runes := []rune(firstLine); len(runes) > 48 {
				firstLine = string(runes[:48]) + "…"
			}
			cmdPreview = firstLine
		}
		if cmdPreview != "" {
			targetSummary = "ssh://" + hostPart + " · " + cmdPreview
		} else {
			targetSummary = "ssh://" + hostPart
		}
	} else {
		var httpCfg executor.HTTPTargetConfig
		_ = json.Unmarshal([]byte(job.TargetConfig), &httpCfg)
		u := httpCfg.URL
		if u == "" {
			u = "-"
		}
		if httpCfg.Method != "" {
			targetSummary = httpCfg.Method + " " + u
		} else {
			targetSummary = u
		}
	}

	var schedSummary string
	switch job.ScheduleType {
	case "CRON":
		schedSummary = job.CronExpr.String
	case "FIXED_RATE":
		sec := int32(0)
		if job.IntervalSec != nil {
			sec = *job.IntervalSec
		}
		schedSummary = fmt.Sprintf("Every %ds", sec)
	case "ONCE":
		schedSummary = "One-time"
	}

	var credName *string
	if job.CredentialID.Valid {
		if n, ok := credNames[job.CredentialID.String]; ok {
			credName = &n
		}
	}

	running := false
	scheduled := false
	if s.registry != nil {
		running = s.registry.IsRunning(job.ID)
		scheduled = s.registry.IsScheduled(job.ID)
	}

	return model.JobViewDTO{
		Job:             model.JobToDTO(job),
		TargetSummary:   targetSummary,
		ScheduleSummary: schedSummary,
		CredentialName:  credName,
		Running:         running,
		Scheduled:       scheduled,
	}
}
