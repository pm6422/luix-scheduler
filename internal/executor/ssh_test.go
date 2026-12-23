package executor

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
	"golang.org/x/crypto/ssh"
)

type multiKeySSHServer struct {
	host       string
	port       int
	ed25519FP  string
	ecdsa256FP string
	rsaFP      string
}

func startMultiKeySSHServer(t *testing.T) multiKeySSHServer {
	t.Helper()

	_, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	edSigner, err := ssh.NewSignerFromKey(edPriv)
	if err != nil {
		t.Fatalf("new ed25519 signer: %v", err)
	}

	ecdsaPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	ecdsaSigner, err := ssh.NewSignerFromKey(ecdsaPriv)
	if err != nil {
		t.Fatalf("new ecdsa signer: %v", err)
	}

	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	rsaSigner, err := ssh.NewSignerFromKey(rsaPriv)
	if err != nil {
		t.Fatalf("new rsa signer: %v", err)
	}

	serverCfg := &ssh.ServerConfig{
		PasswordCallback: func(meta ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if meta.User() == "user" && string(pass) == "pass" {
				return nil, nil
			}
			return nil, errors.New("invalid credentials")
		},
	}
	// Intentionally register ECDSA first to mimic OpenSSH servers advertising multiple host keys.
	serverCfg.AddHostKey(ecdsaSigner)
	serverCfg.AddHostKey(rsaSigner)
	serverCfg.AddHostKey(edSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	done := make(chan struct{})
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sshConn, chans, reqs, err := ssh.NewServerConn(c, serverCfg)
				if err != nil {
					return
				}
				defer sshConn.Close()
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					_ = newChan.Reject(ssh.Prohibited, "disabled in test")
				}
			}(conn)
		}
	}()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	return multiKeySSHServer{
		host:       tcpAddr.IP.String(),
		port:       tcpAddr.Port,
		ed25519FP:  ComputeSHA256Fingerprint(edSigner.PublicKey()),
		ecdsa256FP: ComputeSHA256Fingerprint(ecdsaSigner.PublicKey()),
		rsaFP:      ComputeSHA256Fingerprint(rsaSigner.PublicKey()),
	}
}

func TestSSHSessionFactoryHostKeyNegotiationAndFallback(t *testing.T) {
	srv := startMultiKeySSHServer(t)
	factory := NewSSHSessionFactory(config.Config{})

	t.Run("unpinned dial prefers ed25519", func(t *testing.T) {
		client, fp, err := factory.Dial(context.Background(), srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username: "user",
			Password: "pass",
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.ed25519FP {
			t.Fatalf("expected ed25519 fingerprint %s, got %s", srv.ed25519FP, fp)
		}
	})

	t.Run("pinned ed25519 succeeds", func(t *testing.T) {
		client, fp, err := factory.Dial(context.Background(), srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: srv.ed25519FP,
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.ed25519FP {
			t.Fatalf("expected %s, got %s", srv.ed25519FP, fp)
		}
	})

	t.Run("pinned ecdsa-sha2-nistp256 succeeds via fallback", func(t *testing.T) {
		client, fp, err := factory.Dial(context.Background(), srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: srv.ecdsa256FP,
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.ecdsa256FP {
			t.Fatalf("expected %s, got %s", srv.ecdsa256FP, fp)
		}
	})

	t.Run("pinned ssh-rsa succeeds via fallback", func(t *testing.T) {
		client, fp, err := factory.Dial(context.Background(), srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: srv.rsaFP,
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.rsaFP {
			t.Fatalf("expected %s, got %s", srv.rsaFP, fp)
		}
	})

	t.Run("wrong pinned fingerprint fails with mismatch error", func(t *testing.T) {
		wrongFP := "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		client, _, err := factory.Dial(context.Background(), srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: wrongFP,
		}, 5*time.Second)
		if client != nil {
			_ = client.Close()
			t.Fatal("expected error for wrong fingerprint, got client")
		}
		if err == nil || !strings.Contains(err.Error(), "SSH host key fingerprint mismatch!") {
			t.Fatalf("expected fingerprint mismatch error, got: %v", err)
		}
		if !strings.Contains(err.Error(), srv.ed25519FP) || !strings.Contains(err.Error(), srv.ecdsa256FP) || !strings.Contains(err.Error(), srv.rsaFP) {
			t.Fatalf("expected error to list observed host key fingerprints, got: %v", err)
		}
	})
}

func TestBuildSSHInvocation(t *testing.T) {
	t.Run("script mode sends exports and script via stdin without leaking secrets into remoteCmd", func(t *testing.T) {
		secretVal := "p'a\"s$s `cmd` line1\nline2"
		cmd, stdin, err := BuildSSHInvocation(
			"/opt/scripts",
			"#!/usr/bin/env bash\necho \"$GIT_BACKUP_TOKEN\"",
			"SCRIPT",
			[]ResolvedEnvVar{
				{Name: "GIT_BACKUP_TOKEN", Value: secretVal, IsSecret: true},
				{Name: "RETENTION_DAYS", Value: "14", IsSecret: false},
			},
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd != "cd '/opt/scripts' && bash"+evalStdin {
			t.Fatalf("unexpected remoteCmd: %q", cmd)
		}
		if strings.Contains(cmd, secretVal) || strings.Contains(cmd, "GIT_BACKUP_TOKEN") {
			t.Fatalf("remoteCmd leaked secret or env var: %q", cmd)
		}
		wantExport := "export GIT_BACKUP_TOKEN='p'\\''a\"s$s `cmd` line1\nline2'\nexport RETENTION_DAYS='14'\n"
		if !strings.HasPrefix(stdin, wantExport) {
			t.Fatalf("stdin missing expected exports:\ngot:  %q\nwant prefix: %q", stdin, wantExport)
		}
		if !strings.HasSuffix(stdin, "#!/usr/bin/env bash\necho \"$GIT_BACKUP_TOKEN\"\n") {
			t.Fatalf("stdin missing script body: %q", stdin)
		}
	})

	t.Run("script mode detects sh shebang", func(t *testing.T) {
		cmd, stdin, err := BuildSSHInvocation("", "#!/bin/sh\necho ok", "SCRIPT", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd != "sh"+evalStdin {
			t.Fatalf("unexpected remoteCmd: %q", cmd)
		}
		if stdin != "#!/bin/sh\necho ok\n" {
			t.Fatalf("unexpected stdin: %q", stdin)
		}
	})

	t.Run("command mode without env vars runs directly", func(t *testing.T) {
		cmd, stdin, err := BuildSSHInvocation("/tmp", "/opt/run.sh", "COMMAND", nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd != "cd '/tmp' && /opt/run.sh" || stdin != "" {
			t.Fatalf("unexpected result: cmd=%q stdin=%q", cmd, stdin)
		}
	})

	t.Run("command mode with env vars sends them via stdin", func(t *testing.T) {
		cmd, stdin, err := BuildSSHInvocation("/opt", "./backup.sh", "COMMAND", []ResolvedEnvVar{
			{Name: "API_TOKEN", Value: "tok_1234", IsSecret: true},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd != "cd '/opt' && sh"+evalStdin {
			t.Fatalf("unexpected remoteCmd: %q", cmd)
		}
		want := "export API_TOKEN='tok_1234'\n./backup.sh\n"
		if stdin != want {
			t.Fatalf("got stdin %q, want %q", stdin, want)
		}
	})

	t.Run("invalid env name and NUL byte return error", func(t *testing.T) {
		if _, _, err := BuildSSHInvocation("", "echo hi", "COMMAND", []ResolvedEnvVar{{Name: "BAD-NAME", Value: "x"}}); err == nil {
			t.Fatal("expected error for invalid env name")
		}
		if _, _, err := BuildSSHInvocation("", "echo hi", "COMMAND", []ResolvedEnvVar{{Name: "GOOD", Value: "a\x00b"}}); err == nil {
			t.Fatal("expected error for NUL byte in value")
		}
	})
}

// Runs the invocations in local shells, the way sshd hands them to the login shell.
func TestSSHInvocationSurvivesCommandsReadingStdin(t *testing.T) {
	env := []ResolvedEnvVar{{Name: "TOKEN", Value: "a'b\nc"}}
	for _, c := range []struct {
		name, mode, command string
		env                 []ResolvedEnvVar
		out                 string
		code                int
	}{
		{"bash script", "SCRIPT", "echo 1\ncat\necho 2", nil, "1\n2\n", 0},
		{"sh script", "SCRIPT", "#!/bin/sh\necho 1\ncat\nread x\necho 2", nil, "1\n2\n", 0},
		{"exit code", "SCRIPT", "cat\nexit 7\necho no", nil, "", 7},
		{"set -e", "SCRIPT", "set -e\ncat\nfalse\necho no", nil, "", 1},
		{"last command fails", "SCRIPT", "echo 1\n(exit 5)\n\n", nil, "1\n", 5},
		{"heredoc and function", "SCRIPT", "f() { cat <<'EOF'\n$x \"q\" \\n\nEOF\n}\nf\necho end", nil, "$x \"q\" \\n\nend\n", 0},
		{"exit trap", "SCRIPT", "trap 'echo bye' EXIT\necho 1", nil, "1\nbye\n", 0},
		{"script with env", "SCRIPT", "cat\nprintf '%s|' \"$TOKEN\"", env, "a'b\nc|", 0},
		{"command with env", "COMMAND", "cat; printf '%s|' \"$TOKEN\"; pwd", env, "a'b\nc|/\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			remoteCmd, stdin, err := BuildSSHInvocation("/", c.command, c.mode, c.env)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", "-c", remoteCmd)
			cmd.Stdin = strings.NewReader(stdin)
			out, _ := cmd.CombinedOutput()
			if string(out) != c.out || cmd.ProcessState.ExitCode() != c.code {
				t.Errorf("got %q exit %d, want %q exit %d", out, cmd.ProcessState.ExitCode(), c.out, c.code)
			}
		})
	}
}

func TestRedactSecrets(t *testing.T) {
	secrets := []string{
		"abc",              // too short (< 4), ignored
		"ghp_secret",       // shorter prefix
		"ghp_secret_12345", // longer value must replace first
		"p@ss/w0rd+x",      // has URL-encoded representation
	}
	input := "err: abc token=ghp_secret_12345 partial=ghp_secret url=https://user:p%40ss%2Fw0rd%2Bx@github.com"
	got := RedactSecrets(input, secrets)
	want := "err: abc token=*** partial=*** url=https://user:***@github.com"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestSSHAllowedHostsAndTestConnection(t *testing.T) {
	srv := startMultiKeySSHServer(t)
	cred := auth.CredentialConfig{Username: "user", Password: "pass"}
	connect := func(cred auth.CredentialConfig, allowed ...string) (SSHConnectionTestResult, error) {
		return NewSSHSessionFactory(config.Config{ShellAllowedHosts: allowed}).
			TestConnection(context.Background(), srv.host, srv.port, "SSH_PASSWORD", cred)
	}
	for _, allowed := range [][]string{nil, {"other", " " + srv.host + " "}} {
		if res, err := connect(cred, allowed...); err != nil || res.HostKeyFingerprint != srv.ed25519FP || !strings.HasPrefix(res.ServerVersion, "SSH-2.0") {
			t.Errorf("allowed %q: %+v, %v", allowed, res, err)
		}
	}
	if _, err := connect(cred, "other"); err == nil || !strings.Contains(err.Error(), "not in allowed hosts") {
		t.Errorf("a host outside the allowlist was contacted: %v", err)
	}
	cred.Password = "wrong"
	if _, err := connect(cred); err == nil {
		t.Error("a wrong password was accepted")
	}
}
