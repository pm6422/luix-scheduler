package auth

import (
	"testing"
)

func TestHmacSignerCanonical(t *testing.T) {
	headers, err := SignHeaders("my-secret", 1700000000, &SigningRequestContext{
		Method:       "post",
		PathAndQuery: "https://example.com/hook?a=1",
		Body:         `{"ok":true}`,
	})
	if err != nil {
		t.Fatalf("SignHeaders: %v", err)
	}
	if headers[HeaderTimestamp] != "1700000000" {
		t.Fatalf("unexpected timestamp: %q", headers[HeaderTimestamp])
	}
	wantSig := "sha256=" + ComputeHex("my-secret", `1700000000.POST.https://example.com/hook?a=1.{"ok":true}`)
	if headers[HeaderSignature] != wantSig {
		t.Fatalf("signature = %q, want %q", headers[HeaderSignature], wantSig)
	}
}

func TestMaskSecret(t *testing.T) {
	if got := MaskSecret("   "); got != "(empty)" {
		t.Fatalf("got %q", got)
	}
	if got := MaskSecret("123456"); got != "******" {
		t.Fatalf("got %q", got)
	}
	if got := MaskSecret("sk_live_abcdef"); got != "sk_••••def" {
		t.Fatalf("got %q", got)
	}
}
