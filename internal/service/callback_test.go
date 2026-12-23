package service

import "testing"

func TestParseCallback(t *testing.T) {
	const form = "application/x-www-form-urlencoded"
	for _, c := range []struct {
		name, query, contentType, body string
		status, message, errMsg        string // status after resolving
	}{
		{name: "empty", status: "SUCCEEDED"},
		{name: "JSON", body: `{"Status":"failed","message":"m","error":"e"}`, status: "FAILED", message: "m", errMsg: "e"},
		{name: "JSON sent as a form by curl", contentType: form, body: `{"status":"FAILED"}`, status: "FAILED"},
		{name: "JSON with a byte order mark", body: "\uFEFF{\"status\":\"FAILED\"}", status: "FAILED"},
		{name: "null fields", body: `{"status":"OK","message":null,"error":null}`, status: "SUCCEEDED"},
		{name: "an error object", body: `{"error":{"code":7}}`, status: "FAILED", errMsg: `{"code":7}`},
		{name: "foreign JSON", body: `{"code":0}`, status: "SUCCEEDED", message: `{"code":0}`},
		{name: "a list", body: `[1,2]`, status: "SUCCEEDED", message: `[1,2]`},
		{name: "form", contentType: form + "; charset=utf-8", body: "status=FAILED&error=disk+full", status: "FAILED", errMsg: "disk full"},
		{name: "text sent as a form by curl", contentType: form, body: "copied 100% of a=b", status: "SUCCEEDED", message: "copied 100% of a=b"},
		{name: "text", contentType: "text/plain", body: " done, 0 failed\n", status: "SUCCEEDED", message: "done, 0 failed"},
		{name: "a status word", body: "failed\n", status: "FAILED", message: "failed"},
		{name: "a quoted status word", body: `"FAILED"`, status: "FAILED", message: `"FAILED"`},
		{name: "query and text", query: "FAILED", body: "disk full", status: "FAILED", message: "disk full"},
		{name: "query wins", query: "failed", body: `{"status":"OK"}`, status: "FAILED"},
		{name: "query and broken JSON", query: "FAILED", body: `{"a"`, status: "FAILED", message: `{"a"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, err := ParseCallback(c.query, c.contentType, []byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			status, err := resolveCallbackStatus(p)
			if err != nil || status != c.status || p.Message != c.message || p.Error != c.errMsg {
				t.Errorf("got %s %+v, %v", status, *p, err)
			}
		})
	}
	if p, err := ParseCallback("", form, []byte("status=OK&httpStatus=204")); err != nil || p.HTTPStatus == nil || *p.HTTPStatus != 204 {
		t.Errorf("form: %+v, %v", p, err)
	}
	if p, err := ParseCallback("", "", []byte(`{"httpStatus":503,"status":"FAILED"}`)); err != nil || p.HTTPStatus == nil || *p.HTTPStatus != 503 {
		t.Errorf("JSON: %+v, %v", p, err)
	}
	// Broken or odd reports are refused instead of being taken for a success.
	if _, err := ParseCallback("", "", []byte(`{"status":"FAILED","error":"a "b""}`)); err == nil {
		t.Error("broken JSON was accepted")
	}
	for _, body := range []string{`{"status":500}`, `{"status":false}`, `{"status":"maybe"}`} {
		p, err := ParseCallback("", "", []byte(body))
		if err == nil {
			_, err = resolveCallbackStatus(p)
		}
		if err == nil {
			t.Errorf("%s was accepted", body)
		}
	}
}
