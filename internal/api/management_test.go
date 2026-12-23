package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/model"
	"github.com/pm6422/luix-scheduler/internal/service"
)

// TestManagement edits jobs, credentials, variables, alert channels and logs through the API.
func TestManagement(t *testing.T) {
	ctx := context.Background()
	st := newStack(t)

	// call expects the status and, for errors, want in the message; a successful body is decoded into dst.
	call := func(t *testing.T, method, target, body string, status int, want string, dst any) {
		t.Helper()
		w := st.do(method, target, body)
		if w.Code != status || !strings.Contains(strings.ReplaceAll(w.Body.String(), `\u0026`, "&"), want) {
			t.Fatalf("%s %s %s: got %d %s, want %d %q", method, target, body, w.Code, w.Body.String(), status, want)
		}
		if dst != nil {
			if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
				t.Fatal(err)
			}
		}
	}
	idOf := func(t *testing.T, table, name string) (id string) {
		t.Helper()
		if err := st.pool.QueryRow(ctx, `SELECT id FROM `+table+` WHERE name = $1`, name).Scan(&id); err != nil {
			t.Fatalf("%s %s: %v", table, name, err)
		}
		return id
	}
	addVariable := func(t *testing.T, name, value string, secret bool) string {
		t.Helper()
		var v service.VariableView
		call(t, "POST", "/api/variables", fmt.Sprintf(`{"name":%q,"value":%q,"isSecret":%v}`, name, value, secret), 200, "", &v)
		return v.ID
	}
	const cron = `"projectGroup":"ops","scheduleType":"CRON","cronExpr":"0 0 9 * * *","timezone":"UTC"`
	addJob := func(t *testing.T, name, rest string) string {
		t.Helper()
		call(t, "POST", "/api/jobs", fmt.Sprintf(`{"name":%q,%s,%s}`, name, cron, rest), 200, "", nil)
		return idOf(t, "job_definition", name)
	}
	waitRun := func(t *testing.T, runID string) model.JobExecutionDTO {
		t.Helper()
		for range 100 {
			if e, err := st.queries.GetExecutionByID(ctx, runID); err == nil && e.Status != "RUNNING" {
				return model.ExecutionToDTO(e)
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("run %s did not finish", runID)
		return model.JobExecutionDTO{}
	}

	t.Run("variables", func(t *testing.T) {
		for body, want := range map[string]string{
			`{"name":" ","value":"v"}`:                                "name is required",
			`{"name":"1A","value":"v"}`:                               "must start with",
			`{"name":"A-B","value":"v"}`:                              "must start with",
			`{"name":"` + strings.Repeat("A", 101) + `","value":"v"}`: "at most 100",
			`{"name":"EMPTY"}`:                                        "value is required",
			`{"name":"NUL","value":"a\u0000b"}`:                       "NUL",
			`{`:                                                       "Invalid request body",
		} {
			call(t, "POST", "/api/variables", body, 400, want, nil)
		}
		secretID := addVariable(t, " db_pass ", "hunter2-secret", true)
		plainID := addVariable(t, "REGION", strings.Repeat("中", 90), false)
		call(t, "POST", "/api/variables", `{"name":"DB_PASS","value":"x"}`, 400, "already exists", nil)

		// The secret is never sent back, nor stored readable.
		var list []service.VariableView
		call(t, "GET", "/api/variables", "", 200, "", &list)
		if len(list) != 2 || list[0].Name != "DB_PASS" || list[0].Value != "" || strings.Contains(list[0].MaskedValue, "hunter") {
			t.Fatalf("list = %+v", list)
		}
		if list[1].MaskedValue != strings.Repeat("中", 80)+"…" {
			t.Errorf("long value is shown as %q", list[1].MaskedValue)
		}
		var form service.VariableForm
		call(t, "GET", "/api/variables/"+secretID, "", 200, "", &form)
		if form.Value != "" || !form.HasStoredValue {
			t.Fatalf("form = %+v", form)
		}
		row, err := st.queries.GetVariableByID(ctx, secretID)
		if err != nil || strings.Contains(row.ValueEncrypted, "hunter") {
			t.Fatalf("stored value %q, %v", row.ValueEncrypted, err)
		}

		// An empty value keeps the stored one, but cannot turn a secret into readable text.
		call(t, "PUT", "/api/variables/"+secretID, `{"name":"DB_PASS","isSecret":true,"description":"db"}`, 200, "", nil)
		if after, _ := st.queries.GetVariableByID(ctx, secretID); after.ValueEncrypted != row.ValueEncrypted || after.Description.String != "db" {
			t.Fatal("editing the description changed the value")
		}
		call(t, "PUT", "/api/variables/"+secretID, `{"name":"DB_PASS","isSecret":false}`, 400, "requires entering a new value", nil)
		call(t, "PUT", "/api/variables/"+plainID, `{"name":"DB_PASS","value":"x"}`, 400, "already exists", nil)
		call(t, "PUT", "/api/variables/nope", `{"name":"X","value":"x"}`, 400, "not found", nil)

		// A variable in use can neither be renamed nor deleted.
		jobID := addJob(t, "uses-var", `"httpUrl":"https://example.com/{{REGION}}"`)
		call(t, "PUT", "/api/variables/"+plainID, `{"name":"AREA","value":"eu"}`, 409, "Cannot rename", nil)
		call(t, "PUT", "/api/variables/"+plainID, `{"name":"REGION","value":"eu"}`, 200, `"usageCount":1`, nil)
		call(t, "DELETE", "/api/variables/"+plainID, "", 409, "still referenced by 1 job", nil)
		call(t, "DELETE", "/api/jobs/"+jobID, "", 204, "", nil)
		call(t, "PUT", "/api/variables/"+plainID, `{"name":"AREA","value":"eu"}`, 200, "", nil)
		for _, id := range []string{plainID, secretID} {
			call(t, "DELETE", "/api/variables/"+id, "", 204, "", nil)
		}
		call(t, "GET", "/api/variables", "", 200, "[]", nil)
	})

	t.Run("credentials", func(t *testing.T) {
		tokens := 0
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/token":
				tokens++
				_, _ = fmt.Fprintf(w, `{"access_token":"access-token-%d","expires_in":600}`, tokens)
			case r.Header.Get("X-Key") != "new-secret-key" && !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access-token-"):
				w.WriteHeader(http.StatusUnauthorized)
			}
		}))
		defer target.Close()

		for body, want := range map[string]string{
			`{"authType":"API_KEY","apiKey":"k"}`:                                                       "name is required",
			`{"name":"x"}`:                                                                              "Auth type is required",
			`{"name":"x","authType":"FOO"}`:                                                             "Unsupported auth type",
			`{"name":"x","authType":"API_KEY"}`:                                                         "API key is required",
			`{"name":"x","authType":"BEARER_TOKEN"}`:                                                    "Bearer token is required",
			`{"name":"x","authType":"BASIC_AUTH","username":"u"}`:                                       "Password is required",
			`{"name":"x","authType":"HMAC_SHA256"}`:                                                     "HMAC secret is required",
			`{"name":"x","authType":"OAUTH2_CLIENT_CREDENTIALS","tokenUrl":"ftp://x"}`:                  "Token URL must be",
			`{"name":"x","authType":"OAUTH2_CLIENT_CREDENTIALS","tokenUrl":"https://x","clientId":"c"}`: "Client secret is required",
			`{"name":"x","authType":"SSH_PRIVATE_KEY","username":"u"}`:                                  "private key is required",
			`{"name":"x","authType":"SSH_PASSWORD","username":"u"}`:                                     "SSH password is required",
		} {
			call(t, "POST", "/api/credentials", body, 400, want, nil)
		}
		call(t, "POST", "/api/credentials", `{"name":"key","authType":"API_KEY","headerName":"X-Key","apiKey":"old-secret-key"}`, 200, "", nil)
		call(t, "POST", "/api/credentials", `{"name":"key","authType":"API_KEY","apiKey":"k"}`, 400, "already exists", nil)
		id := idOf(t, "auth_credential", "key")

		// The edit form says that a secret exists without revealing it; saving it blank keeps the secret.
		w := st.do("GET", "/api/credentials/"+id, "")
		if strings.Contains(w.Body.String(), "secret-key") || !strings.Contains(w.Body.String(), `"hasStoredSecret":true`) {
			t.Fatalf("form = %s", w.Body.String())
		}
		test := func(t *testing.T, id, url string, want bool) service.CredentialTestResult {
			t.Helper()
			var res service.CredentialTestResult
			call(t, "POST", "/api/credentials/"+id+"/test", `{"testUrl":"`+url+`"}`, 200, "", &res)
			if res.Success != want {
				t.Fatalf("test result = %+v, want success=%v", res, want)
			}
			return res
		}
		if res := test(t, id, target.URL, false); res.HTTPStatus == nil || *res.HTTPStatus != 401 {
			t.Fatalf("old key: %+v", res)
		}
		call(t, "PUT", "/api/credentials/"+id, `{"name":"key","authType":"API_KEY","headerName":"X-Key","apiKey":"new-secret-key"}`, 200, "", nil)
		call(t, "PUT", "/api/credentials/"+id, `{"name":"renamed","authType":"API_KEY","headerName":"X-Key"}`, 200, "", nil)
		test(t, id, target.URL, true)
		test(t, id, "", true)
		test(t, id, "http://127.0.0.1:1", false)
		// Another type does not inherit the old secret.
		call(t, "PUT", "/api/credentials/"+id, `{"name":"renamed","authType":"BEARER_TOKEN"}`, 400, "Bearer token is required", nil)

		call(t, "POST", "/api/credentials", `{"name":"oauth","authType":"OAUTH2_CLIENT_CREDENTIALS","tokenUrl":"`+target.URL+`/token","clientId":"c","clientSecret":"s"}`, 200, "", nil)
		oauthID := idOf(t, "auth_credential", "oauth")
		if res := test(t, oauthID, "", true); strings.Contains(res.Message, "access-token-1") {
			t.Fatalf("the token is readable: %s", res.Message)
		}
		test(t, oauthID, target.URL, true)
		call(t, "PUT", "/api/credentials/"+oauthID, `{"name":"oauth","authType":"OAUTH2_CLIENT_CREDENTIALS","tokenUrl":"http://127.0.0.1:1","clientId":"c"}`, 200, "", nil)
		test(t, oauthID, target.URL, false)

		call(t, "POST", "/api/credentials", `{"name":"shell","authType":"SSH_PASSWORD","username":"u","password":"p"}`, 200, "", nil)
		sshID := idOf(t, "auth_credential", "shell")
		test(t, sshID, "", true)
		if res := test(t, sshID, "ssh://127.0.0.1:1", false); !strings.Contains(res.Message, "SSH connection failed") {
			t.Fatalf("SSH test: %+v", res)
		}

		jobID := addJob(t, "uses-cred", `"httpUrl":"https://example.com","credentialId":"`+id+`"`)
		call(t, "DELETE", "/api/credentials/"+id, "", 409, "still referenced by 1 job", nil)
		call(t, "DELETE", "/api/jobs/"+jobID, "", 204, "", nil)
		call(t, "DELETE", "/api/credentials/"+id, "", 204, "", nil)
		call(t, "GET", "/api/credentials/"+id, "", 400, "not found", nil)
		call(t, "POST", "/api/credentials/"+id+"/test", "", 400, "not found", nil)
	})

	t.Run("job forms", func(t *testing.T) {
		call(t, "POST", "/api/credentials", `{"name":"ssh-form","authType":"SSH_PASSWORD","username":"u","password":"p"}`, 200, "", nil)
		sshID := idOf(t, "auth_credential", "ssh-form")
		varID := addVariable(t, "TOKEN", "variable-secret", true)

		ssh := `"executorType":"SSH_SHELL","credentialId":"` + sshID + `","sshHost":"h","sshCommand":"ls",`
		once := `"projectGroup":"g","name":"n","httpUrl":"https://x","scheduleType":"ONCE","timezone":"Asia/Shanghai",`
		for body, want := range map[string]string{
			`{"name":"n",` + cron + `}`:                                                                                "Target URL is required",
			`{"name":"n",` + cron + `,"httpUrl":"ftp://x"}`:                                                            "Target URL must be",
			`{"name":"n",` + cron + `,"httpUrl":"https://x/{{MISSING}}"}`:                                              "Variable not found: MISSING",
			`{"name":"n",` + cron + `,"httpUrl":"https://x","httpHeadersText":"no colon"}`:                             "Invalid header line",
			`{"name":"n",` + cron + `,"httpUrl":"https://x","httpHeadersText":"{\"a\":1}"}`:                            "Invalid headers JSON",
			`{"projectGroup":"g","httpUrl":"https://x"}`:                                                               "Job name is required",
			`{"name":"n","httpUrl":"https://x"}`:                                                                       "Project group is required",
			`{"projectGroup":"g","name":"n","httpUrl":"https://x","cronExpr":"nope"}`:                                  "",
			`{"projectGroup":"g","name":"n","httpUrl":"https://x","scheduleType":"FIXED_RATE"}`:                        "at least 1 second",
			`{"projectGroup":"g","name":"n","scheduleType":"WEEKLY"}`:                                                  "unsupported schedule type",
			`{"projectGroup":"g","name":"n","timezone":"Mars/Base"}`:                                                   "",
			`{` + once + `"enabled":true}`:                                                                             "date & time is required",
			`{` + once + `"onceRunAt":"tomorrow"}`:                                                                     "Invalid one-time trigger",
			`{` + once + `"onceRunAt":"2020-01-01T10:00"}`:                                                             "must be in the future",
			`{"name":"n",` + cron + `,"executorType":"SSH_SHELL"}`:                                                     "SSH credential is required",
			`{"name":"n",` + ssh + cron + `,"sshHost":" "}`:                                                            "SSH host is required",
			`{"name":"n",` + ssh + cron + `,"sshCommand":" "}`:                                                         "SSH command is required",
			`{"name":"n",` + ssh + cron + `,"sshEnv":[{"name":"1X","source":"INLINE"}]}`:                               "Invalid environment variable name",
			`{"name":"n",` + ssh + cron + `,"sshEnv":[{"name":"X","source":"INLINE"},{"name":"X","source":"INLINE"}]}`: "Duplicate environment variable",
			`{"name":"n",` + ssh + cron + `,"sshEnv":[{"name":"X","source":"VARIABLE"}]}`:                              "Variable selection is required",
			`{"name":"n",` + ssh + cron + `,"sshEnv":[{"name":"X","source":"VARIABLE","variableId":"no"}]}`:            "Variable not found for 'X'",
			`{"name":"n",` + ssh + cron + `,"sshEnv":[{"name":"X","source":"FILE"}]}`:                                  "Unsupported environment variable source",
		} {
			call(t, "POST", "/api/jobs", body, 400, want, nil)
		}

		// What was saved comes back in the editor, and saving it again changes nothing.
		roundTrip := func(t *testing.T, id string) service.JobForm {
			t.Helper()
			before := st.do("GET", "/api/jobs/"+id, "").Body.String()
			call(t, "PUT", "/api/jobs/"+id, before, 200, "", nil)
			if after := st.do("GET", "/api/jobs/"+id, "").Body.String(); after != before {
				t.Fatalf("saving the form again changed it:\n%s\n%s", before, after)
			}
			var form service.JobForm
			if err := json.Unmarshal([]byte(before), &form); err != nil {
				t.Fatal(err)
			}
			return form
		}
		httpID := addJob(t, "http", `"httpUrl":"https://x/{{TOKEN}}","httpHeadersText":"B: 2\r\n# note\nA: 1:1\nC: 3","httpBody":"{\"k\":1}","httpExpectedStatus":"200-204"`)
		form := roundTrip(t, httpID)
		if form.HTTPHeadersText != "A: 1:1\nB: 2\nC: 3" || form.HTTPMethod != "POST" || form.HTTPBody != `{"k":1}` ||
			form.HTTPExpectedStatus != "200-204" || form.TimeoutSec != 30 || form.RetryBackoffSec != 5 || form.ConcurrencyPolicy != "FORBID" || !*form.Enabled {
			t.Fatalf("form = %+v", form)
		}
		sshJob := addJob(t, "ssh", ssh+`"sshPort":2222,"sshWorkingDir":"/srv","sshCommandMode":"SCRIPT","sshCommand":"a\r\nb","executionMode":"ASYNC_CALLBACK",
			"sshEnv":[{"name":"T","source":"variable","variableId":"`+varID+`"},{"name":"E","source":"INLINE","value":"v"}]`)
		form = roundTrip(t, sshJob)
		if form.SSHCommand != "a\nb" || *form.SSHPort != 2222 || form.SSHWorkingDir != "/srv" || form.SSHCommandMode != "SCRIPT" ||
			form.ExecutionMode != "SYNC" || len(form.SSHEnv) != 2 || form.SSHEnv[0].VariableID != varID || form.SSHEnv[1].Value != "v" {
			t.Fatalf("form = %+v", form)
		}
		call(t, "DELETE", "/api/variables/"+varID, "", 409, "still referenced by 2 job", nil)

		// One-time jobs are entered and shown in the job's own time zone.
		shanghai, _ := time.LoadLocation("Asia/Shanghai")
		at := time.Now().Add(48 * time.Hour).In(shanghai).Truncate(time.Minute)
		call(t, "POST", "/api/jobs", `{"projectGroup":"other","name":"once","httpUrl":"https://x","scheduleType":"ONCE","timezone":"Asia/Shanghai","onceRunAt":"`+at.Format("2006-01-02T15:04")+`"}`, 200, "", nil)
		onceID := idOf(t, "job_definition", "once")
		if form = roundTrip(t, onceID); form.OnceRunAt != at.Format("2006-01-02T15:04") {
			t.Fatalf("one-time run is shown as %s, want %s", form.OnceRunAt, at)
		}
		if job, _ := st.queries.GetJobByID(ctx, onceID); job.NextRunAt == nil || !job.NextRunAt.Equal(at) {
			t.Fatalf("next run %v, want %v", job.NextRunAt, at)
		}

		// The list shows what each job does.
		var views []model.JobViewDTO
		call(t, "GET", "/api/jobs?group=ops&q=SRV", "", 200, "", &views)
		if len(views) != 1 || views[0].TargetSummary != "ssh://h:2222 · Inline script (2 lines)" || views[0].ScheduleSummary != "0 0 9 * * *" ||
			views[0].CredentialName == nil || *views[0].CredentialName != "ssh-form" || !views[0].Scheduled {
			t.Fatalf("views = %+v", views)
		}
		call(t, "GET", "/api/jobs/groups", "", 200, `["ops","other"]`, nil)

		// Editing the schedule replaces the timer; disabling removes it.
		call(t, "PUT", "/api/jobs/"+httpID, `{"projectGroup":"ops","name":"http","httpUrl":"https://x","scheduleType":"FIXED_RATE","intervalSec":600}`, 200, "", nil)
		if job, _ := st.queries.GetJobByID(ctx, httpID); job.CronExpr.Valid || *job.IntervalSec != 600 || time.Until(*job.NextRunAt) > 11*time.Minute {
			t.Fatalf("job after the edit: %+v", job)
		}
		var view model.JobViewDTO
		call(t, "POST", "/api/jobs/"+httpID+"/toggle", "", 200, "", &view)
		if view.Scheduled || view.Job.Enabled || view.Job.NextRunAt != nil || view.ScheduleSummary != "Every 600s" {
			t.Fatalf("disabled job: %+v", view)
		}
		for _, r := range []struct{ method, path string }{{"GET", ""}, {"PUT", ""}, {"POST", "/toggle"}, {"POST", "/run"}} {
			call(t, r.method, "/api/jobs/nope"+r.path, `{}`, 400, "Job not found", nil)
		}
		for _, id := range []string{httpID, sshJob, onceID} {
			call(t, "DELETE", "/api/jobs/"+id, "", 204, "", nil)
		}
		call(t, "DELETE", "/api/variables/"+varID, "", 204, "", nil)
	})

	t.Run("run now with variables, credential and callback", func(t *testing.T) {
		var got *http.Request
		var body string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			got, body = r, string(raw)
			_, _ = w.Write([]byte("echo " + body))
		}))
		defer srv.Close()
		varID := addVariable(t, "HOOK", "topsecret", true)
		addVariable(t, "HOST", srv.URL, false)
		call(t, "POST", "/api/credentials", `{"name":"bearer","authType":"BEARER_TOKEN","token":"abc"}`, 200, "", nil)
		credID := idOf(t, "auth_credential", "bearer")
		jobID := addJob(t, "run-now", `"httpUrl":"{{HOST}}/{{HOOK}}","httpHeadersText":"X-Hook: {{HOOK}}","httpBody":"{{HOOK}} {{lower}}","credentialId":"`+credID+`"`)

		var run struct{ RunID, JobName string }
		call(t, "POST", "/api/jobs/"+jobID+"/run", "", 200, "", &run)
		exec := waitRun(t, run.RunID)
		if exec.Status != "SUCCEEDED" || exec.TriggerType != "MANUAL" || run.JobName != "run-now" {
			t.Fatalf("run = %+v (%s)", exec, model.StrVal(exec.ErrorMessage))
		}
		if got.URL.Path != "/topsecret" || got.Header.Get("X-Hook") != "topsecret" || got.Header.Get("Authorization") != "Bearer abc" || body != "topsecret {{lower}}" {
			t.Fatalf("request: %s %v %q", got.URL, got.Header, body)
		}
		if *exec.ResponseSnippet != "echo *** {{lower}}" {
			t.Fatalf("snippet = %q", *exec.ResponseSnippet)
		}

		// A variable that has disappeared fails the run instead of sending the placeholder.
		if _, err := st.pool.Exec(ctx, `DELETE FROM app_variable WHERE id = $1`, varID); err != nil {
			t.Fatal(err)
		}
		got = nil
		call(t, "POST", "/api/jobs/"+jobID+"/run", "", 200, "", &run)
		if exec = waitRun(t, run.RunID); exec.Status != "FAILED" || got != nil || !strings.Contains(model.StrVal(exec.ErrorMessage), "variable not found: HOOK") {
			t.Fatalf("run = %+v (%s), request sent: %v", exec, model.StrVal(exec.ErrorMessage), got != nil)
		}
		call(t, "DELETE", "/api/jobs/"+jobID, "", 204, "", nil)
	})

	t.Run("callbacks", func(t *testing.T) {
		jobID := addJob(t, "cb", `"httpUrl":"https://x","executionMode":"ASYNC_CALLBACK"`)
		send := func(runID, header, value, body string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("POST", "/api/callbacks/"+runID, strings.NewReader(body))
			r.Header.Set(header, value)
			w := httptest.NewRecorder()
			st.router.ServeHTTP(w, r)
			return w
		}
		for i, c := range []struct{ body, status, errMsg string }{
			{``, "SUCCEEDED", ""},
			{`{"status":"ok","message":"done"}`, "SUCCEEDED", ""},
			{`{"status":"error","error":"disk full","message":"m"}`, "FAILED", "disk full"},
			{`{"status":"FAILED","message":"only a message"}`, "FAILED", "only a message"},
			{`{"status":"FAILED"}`, "FAILED", "Downstream reported FAILED"},
			{`{"error":"no status"}`, "FAILED", "no status"},
			{`all 12 files copied`, "SUCCEEDED", ""},
			{`FAILED`, "FAILED", "FAILED"},
		} {
			runID := fmt.Sprintf("cb-%d", i)
			if _, err := st.queries.CreateExecution(ctx, db.CreateExecutionParams{ID: runID, JobID: jobID, TriggerType: "MANUAL", Status: "RUNNING",
				Attempt: 1, CallbackTokenHash: model.PgText(engine.HashCallbackToken("tok")), StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			for _, token := range []string{"", "Bearer ", "Bearer wrong", "Basic tok"} {
				if w := send(runID, "Authorization", token, c.body); w.Code != 401 {
					t.Fatalf("token %q: got %d", token, w.Code)
				}
			}
			if w := send(runID, "Authorization", "bearer tok", `{"status":"maybe"}`); w.Code != 400 {
				t.Fatalf("unknown status: got %d", w.Code)
			}
			if w := send(runID, "Authorization", "bearer tok", c.body); w.Code != 200 {
				t.Fatalf("%s: got %d %s", c.body, w.Code, w.Body)
			}
			if exec := waitRun(t, runID); exec.Status != c.status || model.StrVal(exec.ErrorMessage) != c.errMsg {
				t.Errorf("%s: %s %q", c.body, exec.Status, model.StrVal(exec.ErrorMessage))
			}
			if w := send(runID, "X-Job-Callback-Token", "tok", c.body); w.Code != 409 {
				t.Errorf("second callback: got %d", w.Code)
			}
		}
		// The address alone can report a failure, whatever the body is.
		if _, err := st.queries.CreateExecution(ctx, db.CreateExecutionParams{ID: "cb-query", JobID: jobID, TriggerType: "MANUAL", Status: "RUNNING",
			Attempt: 1, CallbackTokenHash: model.PgText(engine.HashCallbackToken("tok")), StartedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if w := send("cb-query", "X-Job-Callback-Token", "tok", `{"status":"FAILED","error":"bad "quotes""}`); w.Code != 400 {
			t.Errorf("broken JSON: got %d", w.Code)
		}
		if w := send("cb-query?status=FAILED", "X-Job-Callback-Token", "tok", "disk full"); w.Code != 200 { // still open
			t.Errorf("got %d %s", w.Code, w.Body)
		}
		if exec := waitRun(t, "cb-query"); exec.Status != "FAILED" || model.StrVal(exec.ErrorMessage) != "disk full" {
			t.Errorf("got %s %q", exec.Status, model.StrVal(exec.ErrorMessage))
		}
		if w := send("nope", "X-Job-Callback-Token", "tok", ""); w.Code != 404 {
			t.Errorf("unknown run: got %d", w.Code)
		}
		call(t, "DELETE", "/api/jobs/"+jobID, "", 204, "", nil)
	})

	t.Run("alert channels", func(t *testing.T) {
		var pushed map[string]any
		var authHeader string
		status := 200
		ntfy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader = r.Header.Get("Authorization")
			pushed = nil
			_ = json.NewDecoder(r.Body).Decode(&pushed)
			w.WriteHeader(status)
		}))
		defer ntfy.Close()
		channel := func(extra string) string {
			return `{"name":"ops","serverUrl":"` + ntfy.URL + `","topic":"alerts","priority":5,"notifyFailed":true` + extra + `}`
		}
		for body, want := range map[string]string{
			`{"topic":"t","notifyFailed":true}`:                            "name is required",
			`{"name":"n","notifyFailed":true}`:                             "Topic is required",
			`{"name":"n","topic":"t"}`:                                     "At least one notify event",
			`{"name":"n","topic":"t","serverUrl":"x","notifyFailed":true}`: "Server URL must be",
		} {
			call(t, "POST", "/api/alerts", body, 400, want, nil)
		}
		call(t, "POST", "/api/alerts", channel(`,"token":"tk_secret_123","projectGroupsText":"a, b"`), 200, "", nil)
		id := idOf(t, "alert_channel", "ops")

		var form service.AlertChannelForm
		call(t, "GET", "/api/alerts/"+id, "", 200, "", &form)
		if form.Token != "" || !form.HasStoredToken || form.ProjectGroupsText != "a, b" || form.FailThreshold != 1 || form.Priority != 5 ||
			!form.NotifyFailed || form.NotifyTimeout || form.NotifyRecovered || !*form.Enabled {
			t.Fatalf("form = %+v", form)
		}

		// Saving without a token keeps it; it is removed only when asked.
		push := func(t *testing.T, success bool, token string) {
			t.Helper()
			var res service.TestPushResult
			call(t, "POST", "/api/alerts/"+id+"/test", "", 200, "", &res)
			if res.Success != success || authHeader != token || pushed["topic"] != "alerts" || pushed["priority"] != 5.0 {
				t.Fatalf("push: %+v, auth %q, message %v", res, authHeader, pushed)
			}
		}
		call(t, "PUT", "/api/alerts/"+id, channel(`,"failThreshold":3`), 200, "", nil)
		push(t, true, "Bearer tk_secret_123")
		status = 403
		push(t, false, "Bearer tk_secret_123")
		status = 200
		call(t, "PUT", "/api/alerts/"+id, channel(`,"clearToken":true`), 200, "", nil)
		push(t, true, "")

		call(t, "POST", "/api/alerts/"+id+"/toggle", "", 200, `"enabled":false`, nil)
		call(t, "PUT", "/api/alerts/"+id, channel(""), 200, "", nil)
		call(t, "GET", "/api/alerts", "", 200, `"enabled":false`, nil)
		call(t, "DELETE", "/api/alerts/"+id, "", 204, "", nil)
		call(t, "POST", "/api/alerts/"+id+"/test", "", 400, "not found", nil)
	})

	t.Run("logs", func(t *testing.T) {
		a := addJob(t, "log-a", `"httpUrl":"https://x"`)
		b := addJob(t, "log-b", `"httpUrl":"https://x"`)
		if _, err := st.pool.Exec(ctx, `DELETE FROM job_execution`); err != nil {
			t.Fatal(err)
		}
		add := func(id, jobID, status string, age time.Duration) {
			t.Helper()
			if _, err := st.queries.CreateExecution(ctx, db.CreateExecutionParams{ID: id, JobID: jobID, TriggerType: "SCHEDULED", Status: status, Attempt: 1, StartedAt: time.Now().Add(-age)}); err != nil {
				t.Fatal(err)
			}
		}
		for i := range 12 {
			add(fmt.Sprintf("a-%02d", i), a, "SUCCEEDED", time.Duration(i)*time.Hour)
		}
		add("b-failed", b, "FAILED", 100*time.Hour)
		add("b-running", b, "RUNNING", 200*time.Hour)

		var res struct {
			Page       model.PageResult[model.LogViewDTO]
			HasRunning bool
		}
		list := func(t *testing.T, query string, total int64, first string) {
			t.Helper()
			call(t, "GET", "/api/logs?"+query, "", 200, "", &res)
			if res.Page.TotalElements != total || len(res.Page.Content) == 0 || res.Page.Content[0].Execution.ID != first {
				t.Fatalf("%s: %+v", query, res.Page)
			}
		}
		list(t, "", 14, "a-00")
		if !res.HasRunning || res.Page.Size != 20 {
			t.Fatalf("result = %+v", res)
		}
		list(t, "size=1&page=1", 14, "a-10") // a page holds at least 10
		if res.Page.HasNext || !res.Page.HasPrevious || len(res.Page.Content) != 4 {
			t.Fatalf("page = %+v", res.Page)
		}
		list(t, "jobId="+b+"&status=failed&page=-1&size=x", 1, "b-failed")
		if v := res.Page.Content[0]; v.JobName != "log-b" || v.ProjectGroup != "ops" {
			t.Fatalf("log = %+v", v)
		}

		call(t, "GET", "/api/logs/b-failed", "", 200, `"jobName":"log-b"`, nil)
		call(t, "GET", "/api/logs/nope", "", 400, "not found", nil)
		call(t, "DELETE", "/api/logs/b-running", "", 409, "running", nil)
		call(t, "DELETE", "/api/logs/a-00", "", 204, "", nil)
		call(t, "DELETE", "/api/logs/a-00", "", 400, "not found", nil)

		// Filters that cannot be read must not turn into "delete everything".
		call(t, "GET", "/api/logs/cleanup/preview?olderThanHours=x", "", 400, "", nil)
		for _, body := range []string{`{"olderThanHours":"6"}`, `{"jobId":`} {
			call(t, "POST", "/api/logs/cleanup", body, 400, "Invalid request body", nil)
		}
		call(t, "GET", "/api/logs/cleanup/preview?olderThanHours=6&jobId="+a, "", 200, `"matchedCount":6`, nil)
		call(t, "POST", "/api/logs/cleanup", `{"olderThanHours":6,"jobId":"`+a+`"}`, 200, `"deletedCount":6`, nil)
		call(t, "POST", "/api/logs/cleanup", `{"status":"failed"}`, 200, `"deletedCount":1`, nil)
		call(t, "POST", "/api/logs/cleanup", "", 200, `"deletedCount":5`, nil)
		list(t, "", 1, "b-running")

		// Expired logs are purged every night; a run that is still open stays.
		add("old", a, "FAILED", 31*24*time.Hour)
		add("recent", a, "FAILED", 29*24*time.Hour)
		add("old-open", a, "RUNNING", 31*24*time.Hour)
		if n, err := engine.NewRetentionCleaner(st.queries, 0).PurgeOnce(ctx); n != 0 || err != nil {
			t.Fatalf("retention 0 purged %d, %v", n, err)
		}
		if n, err := engine.NewRetentionCleaner(st.queries, 30).PurgeOnce(ctx); n != 1 || err != nil {
			t.Fatalf("purged %d, %v", n, err)
		}
		if _, err := st.queries.GetExecutionByID(ctx, "old"); err == nil {
			t.Fatal("the expired log is still there")
		}
	})
}
