package executor

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
)

func TestSSHHandshakeEnds(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") // accepts connections but never answers
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	dial := func(ctx context.Context, timeout time.Duration) time.Duration {
		begin := time.Now()
		_, _, err := NewSSHSessionFactory(config.Config{}).Dial(ctx, "127.0.0.1", port, "SSH_PASSWORD",
			auth.CredentialConfig{Username: "u", Password: "p"}, timeout)
		if err == nil || !strings.Contains(err.Error(), "did not finish") {
			t.Fatalf("err = %v", err)
		}
		return time.Since(begin)
	}
	if took := dial(context.Background(), 200*time.Millisecond); took > 3*time.Second {
		t.Fatalf("timeout took %s", took)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	if took := dial(ctx, time.Minute); took > 3*time.Second {
		t.Fatalf("cancel took %s", took)
	}
}

func TestBoundedBufferKeepsWholeCharacters(t *testing.T) {
	buf := &boundedBuffer{maxBytes: 16384}
	_, _ = buf.Write([]byte(strings.Repeat("中", 6000)))
	if got := buf.String(); !utf8.ValidString(got) || got != strings.Repeat("中", 5461)+"\n...[truncated]" {
		t.Fatalf("unexpected output of %d bytes", len(got))
	}
}
