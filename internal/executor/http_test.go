package executor

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/pm6422/luix-scheduler/internal/db"
)

func TestHTTPTemplateHelpers(t *testing.T) {
	t.Run("ExtractHTTPTemplateVarNames deduplicates and sorts", func(t *testing.T) {
		body := `{"token":"{{SYNC_TOKEN}}","env":"{{APP_ENV}}","dup":"{{API_HOST}}"}`
		target := HTTPTargetConfig{
			URL: "https://{{API_HOST}}/sync?t={{SYNC_TOKEN}}",
			Headers: map[string]string{
				"X-Hook": "{{HOOK_SECRET}}",
				"X-Note": "plain",
			},
			Body: &body,
		}
		got := ExtractHTTPTemplateVarNames(target)
		want := []string{"API_HOST", "APP_ENV", "HOOK_SECRET", "SYNC_TOKEN"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("RenderTemplate substitutes known keys and leaves unknown intact", func(t *testing.T) {
		got := RenderTemplate("https://{{HOST}}/v1?k={{KEY}}&u={{UNKNOWN}}", map[string]string{
			"HOST": "api.example.com",
			"KEY":  "secret123",
		})
		want := "https://api.example.com/v1?k=secret123&u={{UNKNOWN}}"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("SanitizeTemplateURLForValidation handles leading and embedded placeholders", func(t *testing.T) {
		cases := map[string]string{
			"{{API_BASE}}/sync":               "https://placeholder/sync",
			"https://{{API_HOST}}/sync":       "https://placeholder/sync",
			"https://example.com?k={{TOKEN}}": "https://example.com?k=placeholder",
		}
		for in, want := range cases {
			if got := SanitizeTemplateURLForValidation(in); got != want {
				t.Fatalf("input %q: got %q, want %q", in, got, want)
			}
		}
	})
}

func TestHTTPExecutorExecuteUsesResolvedTargetAndRedactsSecrets(t *testing.T) {
	secret := "super_secret_token_9876"
	var gotHeader, gotBody, gotQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		gotHeader = r.Header.Get("X-Secret")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("echo=" + secret))
	}))
	defer srv.Close()

	body := `{"tok":"` + secret + `"}`
	exec := NewHTTPExecutor(10)
	res := exec.Execute(context.Background(), ExecutionContext{
		RunID: "run-1",
		Job: db.JobDefinition{
			ID:            "job-1",
			ExecutorType:  "HTTP",
			ExecutionMode: "SYNC",
			TimeoutSec:    10,
		},
		ResolvedHTTPTarget: &HTTPTargetConfig{
			URL:     srv.URL + "/hook?key=" + secret,
			Method:  http.MethodPost,
			Headers: map[string]string{"X-Secret": secret},
			Body:    &body,
		},
		SecretsToRedact: []string{secret},
	})

	if res.Status != "SUCCEEDED" {
		t.Fatalf("expected SUCCEEDED, got %s (err=%v)", res.Status, res.ErrorMessage)
	}
	if gotQuery != "key="+secret || gotHeader != secret || gotBody != body {
		t.Fatalf("request did not receive resolved values: query=%q header=%q body=%q", gotQuery, gotHeader, gotBody)
	}
	if res.ResponseSnippet == nil || strings.Contains(*res.ResponseSnippet, secret) {
		t.Fatalf("expected secret to be redacted from response snippet, got %v", res.ResponseSnippet)
	}
	if *res.ResponseSnippet != "echo=***" {
		t.Fatalf("got snippet %q, want %q", *res.ResponseSnippet, "echo=***")
	}

	t.Run("redacts secret from IO error messages", func(t *testing.T) {
		resErr := exec.Execute(context.Background(), ExecutionContext{
			RunID: "run-2",
			Job: db.JobDefinition{
				ID:            "job-2",
				ExecutorType:  "HTTP",
				ExecutionMode: "SYNC",
				TimeoutSec:    2,
			},
			ResolvedHTTPTarget: &HTTPTargetConfig{
				URL:    "http://127.0.0.1:1/hook?token=" + secret,
				Method: http.MethodGet,
			},
			SecretsToRedact: []string{secret},
		})
		if resErr.Status != "FAILED" || resErr.ErrorMessage == nil {
			t.Fatalf("expected FAILED with error message, got %+v", resErr)
		}
		if strings.Contains(*resErr.ErrorMessage, secret) {
			t.Fatalf("secret leaked in error message: %s", *resErr.ErrorMessage)
		}
	})
}
