package executor

import (
	"context"

	"github.com/pm6422/luix-scheduler/internal/db"
)

// ExecutionContext carries inputs for a single job attempt.
type ExecutionContext struct {
	RunID              string
	Job                db.JobDefinition
	AuthHeaders        map[string]string
	TriggerType        string
	Attempt            int32
	CallbackURL        string
	CallbackToken      string
	ResolvedHTTPTarget *HTTPTargetConfig
	SecretsToRedact    []string
}

// ExecutionResult captures the outcome of a single execution attempt.
type ExecutionResult struct {
	Status          string
	HTTPStatus      *int32
	ResponseSnippet *string
	ErrorMessage    *string
	Retryable       bool
}

func int32Ptr(v int) *int32 {
	x := int32(v)
	return &x
}

func strPtrNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func Succeeded(httpStatus *int32, snippet string) ExecutionResult {
	return ExecutionResult{
		Status:          "SUCCEEDED",
		HTTPStatus:      httpStatus,
		ResponseSnippet: strPtrNonEmpty(snippet),
		Retryable:       false,
	}
}

func Accepted(httpStatus int, snippet string) ExecutionResult {
	return ExecutionResult{
		Status:          "RUNNING",
		HTTPStatus:      int32Ptr(httpStatus),
		ResponseSnippet: strPtrNonEmpty(snippet),
		Retryable:       false,
	}
}

func Failed(httpStatus *int32, snippet, errMsg string, retryable bool) ExecutionResult {
	return ExecutionResult{
		Status:          "FAILED",
		HTTPStatus:      httpStatus,
		ResponseSnippet: strPtrNonEmpty(snippet),
		ErrorMessage:    strPtrNonEmpty(errMsg),
		Retryable:       retryable,
	}
}

func Timeout(snippet, errMsg string) ExecutionResult {
	return ExecutionResult{
		Status:          "TIMEOUT",
		ResponseSnippet: strPtrNonEmpty(snippet),
		ErrorMessage:    strPtrNonEmpty(errMsg),
		Retryable:       true,
	}
}

// JobExecutor executes jobs of a specific ExecutorType.
type JobExecutor interface {
	Type() string
	Execute(ctx context.Context, execCtx ExecutionContext) ExecutionResult
}

// HTTPTargetConfig matches Java HttpTargetConfig JSON stored in job_definition.target_config.
type HTTPTargetConfig struct {
	URL            string            `json:"url"`
	Method         string            `json:"method"`
	Headers        map[string]string `json:"headers,omitempty"`
	Body           *string           `json:"body,omitempty"`
	ExpectedStatus *string           `json:"expectedStatus,omitempty"`
	VariableIDs    []string          `json:"variableIds,omitempty"`
}

// SSHEnvBinding binds a global variable/secret or inline value as an SSH environment variable.
type SSHEnvBinding struct {
	Name       string `json:"name"`
	Source     string `json:"source"`               // "VARIABLE" or "INLINE"
	VariableID string `json:"variableId,omitempty"` // required when Source == "VARIABLE"
	Value      string `json:"value,omitempty"`      // used when Source == "INLINE"
}

// SSHTargetConfig matches Java SshTargetConfig JSON stored in job_definition.target_config.
type SSHTargetConfig struct {
	Host        string          `json:"host"`
	Port        int             `json:"port"`
	WorkingDir  *string         `json:"workingDir,omitempty"`
	CommandMode string          `json:"commandMode"`
	Command     string          `json:"command"`
	Env         []SSHEnvBinding `json:"env,omitempty"`
}

func (s SSHTargetConfig) IsScriptMode() bool {
	return s.CommandMode == "SCRIPT" || s.CommandMode == "script"
}
