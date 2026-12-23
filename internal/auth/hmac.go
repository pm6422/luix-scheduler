package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

const (
	HeaderTimestamp = "X-Scheduler-Timestamp"
	HeaderSignature = "X-Scheduler-Signature"
)

// SigningRequestContext holds the canonical request attributes signed by HMAC-SHA256.
type SigningRequestContext struct {
	Method string
	URL    string // absolute URL or path; only its path and query are signed
	Body   string
}

func (c SigningRequestContext) normalizedMethod() string {
	m := strings.ToUpper(strings.TrimSpace(c.Method))
	if m == "" {
		return "GET"
	}
	return m
}

// pathWithQuery returns the request target exactly as it is sent to the server.
func (c SigningRequestContext) pathWithQuery() string {
	u, err := url.Parse(strings.TrimSpace(c.URL))
	if err != nil {
		return "/"
	}
	return u.RequestURI()
}

// SignHeaders generates X-Scheduler-Timestamp and X-Scheduler-Signature headers.
func SignHeaders(secret string, epochSeconds int64, ctx *SigningRequestContext) (map[string]string, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("HMAC secret must not be blank")
	}
	effective := SigningRequestContext{Method: "GET", URL: "/"}
	if ctx != nil {
		effective = *ctx
	}
	canonical := BuildCanonicalPayload(epochSeconds, effective)
	sigHex := ComputeHex(secret, canonical)
	return map[string]string{
		HeaderTimestamp: strconv.FormatInt(epochSeconds, 10),
		HeaderSignature: "sha256=" + sigHex,
	}, nil
}

// BuildCanonicalPayload builds "<epochSeconds>.<METHOD>.<pathWithQuery>.<bodyOrEmpty>".
func BuildCanonicalPayload(epochSeconds int64, ctx SigningRequestContext) string {
	return strconv.FormatInt(epochSeconds, 10) + "." + ctx.normalizedMethod() + "." + ctx.pathWithQuery() + "." + ctx.Body
}

// ComputeHex computes lowercase hex HMAC-SHA256 digest.
func ComputeHex(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}
