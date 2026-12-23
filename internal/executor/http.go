package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxResponseSnippetChars = 4096
	// Enough for one character more than the limit, so a longer body is always cut between characters.
	maxResponseReadBytes = (maxResponseSnippetChars + 1) * utf8.UTFMax
)

// HTTPExecutor executes ExecutorType.HTTP jobs with strict timeouts and async callback headers.
type HTTPExecutor struct {
	defaultTimeoutSec int
	transport         *http.Transport
}

func NewHTTPExecutor(defaultTimeoutSec int) *HTTPExecutor {
	if defaultTimeoutSec <= 0 {
		defaultTimeoutSec = 30
	}
	return &HTTPExecutor{
		defaultTimeoutSec: defaultTimeoutSec,
		transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func (e *HTTPExecutor) Type() string {
	return "HTTP"
}

func (e *HTTPExecutor) Execute(ctx context.Context, execCtx ExecutionContext) ExecutionResult {
	job := execCtx.Job
	secrets := execCtx.SecretsToRedact

	var target HTTPTargetConfig
	if execCtx.ResolvedHTTPTarget != nil {
		target = *execCtx.ResolvedHTTPTarget
	} else if err := json.Unmarshal([]byte(job.TargetConfig), &target); err != nil {
		return Failed(nil, "", RedactSecrets("Invalid HTTP target_config JSON: "+err.Error(), secrets), false)
	}
	targetURL := strings.TrimSpace(target.URL)
	if targetURL == "" {
		return Failed(nil, "", "Target URL is required", false)
	}
	parsedURL, err := url.Parse(targetURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		return Failed(nil, "", RedactSecrets("Invalid HTTP URL: "+targetURL, secrets), false)
	}

	method := strings.ToUpper(strings.TrimSpace(target.Method))
	if method == "" {
		method = http.MethodPost
	}

	configuredTimeout := int(job.TimeoutSec)
	if configuredTimeout <= 0 {
		configuredTimeout = e.defaultTimeoutSec
	}
	asyncMode := job.ExecutionMode == "ASYNC_CALLBACK"
	timeoutSec := configuredTimeout
	if asyncMode && timeoutSec > 60 {
		timeoutSec = 60
	}

	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	var bodyReader io.Reader
	bodyStr := ""
	if target.Body != nil {
		bodyStr = *target.Body
	}
	sendBody := bodyStr != "" && SupportsBody(method)
	if sendBody {
		bodyReader = strings.NewReader(bodyStr)
	}

	req, err := http.NewRequestWithContext(reqCtx, method, targetURL, bodyReader)
	if err != nil {
		return Failed(nil, "", RedactSecrets("Invalid HTTP request configuration: "+err.Error(), secrets), false)
	}

	hasContentType := false
	for k, v := range target.Headers {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		req.Header.Set(key, v)
		if strings.EqualFold(key, "content-type") {
			hasContentType = true
		}
	}
	if sendBody && !hasContentType {
		req.Header.Set("Content-Type", "application/json")
	}

	for k, v := range execCtx.AuthHeaders {
		req.Header.Set(k, v)
	}

	req.Header.Set("X-Job-Run-Id", execCtx.RunID)
	req.Header.Set("X-Job-Id", job.ID)
	req.Header.Set("X-Job-Attempt", strconv.Itoa(int(execCtx.Attempt)))
	if asyncMode {
		if strings.TrimSpace(execCtx.CallbackURL) != "" {
			req.Header.Set("X-Job-Callback-Url", execCtx.CallbackURL)
		}
		if strings.TrimSpace(execCtx.CallbackToken) != "" {
			req.Header.Set("X-Job-Callback-Token", execCtx.CallbackToken)
		}
	}

	client := &http.Client{
		Transport: e.transport,
		Timeout:   time.Duration(timeoutSec) * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			return Timeout("", RedactSecrets(fmt.Sprintf("HTTP request timed out after %ds: %s", timeoutSec, err.Error()), secrets))
		}
		return Failed(nil, "", RedactSecrets("HTTP I/O error: "+err.Error(), secrets), true)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseReadBytes))
	snippet := truncateSnippet(RedactSecrets(string(rawBody), secrets))
	statusCode := resp.StatusCode

	expectedSpec := ""
	if target.ExpectedStatus != nil {
		expectedSpec = *target.ExpectedStatus
	}
	if isExpectedStatus(statusCode, expectedSpec) {
		if asyncMode {
			return Accepted(statusCode, snippet)
		}
		return Succeeded(int32Ptr(statusCode), snippet)
	}

	retryable := statusCode >= 500 && statusCode < 600
	wwwAuth := resp.Header.Get("WWW-Authenticate")
	errMsg := fmt.Sprintf("Unexpected HTTP status %d", statusCode)
	if strings.TrimSpace(expectedSpec) != "" {
		errMsg += fmt.Sprintf(" (expected: %s)", strings.TrimSpace(expectedSpec))
	} else {
		errMsg += " (expected: 2xx)"
	}
	if strings.TrimSpace(wwwAuth) != "" {
		errMsg += " | WWW-Authenticate: " + truncateSnippet(wwwAuth)
	}
	return Failed(int32Ptr(statusCode), snippet, RedactSecrets(errMsg, secrets), retryable)
}

// SupportsBody reports whether HTTP jobs send their configured body with method.
func SupportsBody(method string) bool {
	return method == http.MethodPost ||
		method == http.MethodPut ||
		method == http.MethodPatch ||
		method == http.MethodDelete
}

func isExpectedStatus(statusCode int, spec string) bool {
	// Specs saved before they were validated may have invalid parts; those are ignored.
	ranges, _ := ParseExpectedStatus(spec)
	if len(ranges) == 0 {
		return statusCode >= 200 && statusCode < 300
	}
	return slices.ContainsFunc(ranges, func(r StatusRange) bool { return r.From <= statusCode && statusCode <= r.To })
}

// StatusRange is an inclusive range of HTTP status codes.
type StatusRange struct{ From, To int }

// ParseExpectedStatus reads a list such as "200-204,404". It returns all valid parts, and an error if there
// are others. Keep it in sync with isValidExpectedStatus in luix-scheduler-ui/src/lib/schemas.ts.
func ParseExpectedStatus(spec string) ([]StatusRange, error) {
	var ranges []StatusRange
	var firstErr error
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		low, high, isRange := strings.Cut(part, "-")
		if !isRange {
			high = low
		}
		from, errFrom := strconv.Atoi(strings.TrimSpace(low))
		to, errTo := strconv.Atoi(strings.TrimSpace(high))
		if errFrom != nil || errTo != nil || from < 100 || to > 599 || from > to {
			if firstErr == nil {
				firstErr = fmt.Errorf("invalid expected HTTP status '%s': use codes or ranges such as 200-204,404", part)
			}
			continue
		}
		ranges = append(ranges, StatusRange{From: from, To: to})
	}
	return ranges, firstErr
}

func truncateSnippet(body string) string {
	runes := []rune(body)
	if len(runes) <= maxResponseSnippetChars {
		return body
	}
	return string(runes[:maxResponseSnippetChars]) + "\n...[truncated]"
}
