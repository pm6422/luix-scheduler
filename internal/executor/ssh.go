package executor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
	"github.com/pm6422/luix-scheduler/internal/db"
	"golang.org/x/crypto/ssh"
)

// SSHConnectionTestResult captures handshake metadata from testing an SSH credential.
type SSHConnectionTestResult struct {
	HostKeyFingerprint string
	ServerVersion      string
}

// SSHSessionFactory builds authenticated SSH clients with host allowlist and SHA-256 fingerprint pinning.
type SSHSessionFactory struct {
	allowedHosts []string
}

func NewSSHSessionFactory(cfg config.Config) *SSHSessionFactory {
	return &SSHSessionFactory{allowedHosts: cfg.ShellAllowedHosts}
}

func (f *SSHSessionFactory) AssertHostAllowed(host string) error {
	if len(f.allowedHosts) == 0 {
		return nil
	}
	for _, h := range f.allowedHosts {
		if strings.EqualFold(strings.TrimSpace(h), strings.TrimSpace(host)) {
			return nil
		}
	}
	return fmt.Errorf("SSH host '%s' is not in allowed hosts", host)
}

var preferredHostKeyAlgos = []string{
	ssh.KeyAlgoED25519,
	ssh.KeyAlgoECDSA256,
	ssh.KeyAlgoECDSA384,
	ssh.KeyAlgoECDSA521,
	ssh.KeyAlgoRSASHA512,
	ssh.KeyAlgoRSASHA256,
}

type hostKeyCandidate struct {
	keyType string
	algos   []string
}

var fallbackHostKeyCandidates = []hostKeyCandidate{
	{keyType: ssh.KeyAlgoED25519, algos: []string{ssh.KeyAlgoED25519}},
	{keyType: ssh.KeyAlgoECDSA256, algos: []string{ssh.KeyAlgoECDSA256}},
	{keyType: ssh.KeyAlgoECDSA384, algos: []string{ssh.KeyAlgoECDSA384}},
	{keyType: ssh.KeyAlgoECDSA521, algos: []string{ssh.KeyAlgoECDSA521}},
	{keyType: ssh.KeyAlgoRSA, algos: []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}},
}

func (f *SSHSessionFactory) dialWithAlgos(
	addr string,
	user string,
	methods []ssh.AuthMethod,
	expectedNorm string,
	algos []string,
	connectTimeout time.Duration,
) (client *ssh.Client, observedFP string, observedKeyType string, hostKeyMatched bool, mismatch bool, err error) {
	hostKeyCallback := func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		observedFP = ComputeSHA256Fingerprint(key)
		observedKeyType = key.Type()
		if expectedNorm != "" && observedFP != expectedNorm {
			mismatch = true
			return fmt.Errorf("SSH host key fingerprint mismatch! Expected %s but got %s", expectedNorm, observedFP)
		}
		hostKeyMatched = true
		return nil
	}

	clientCfg := &ssh.ClientConfig{
		User:              user,
		Auth:              methods,
		HostKeyCallback:   hostKeyCallback,
		HostKeyAlgorithms: algos,
		Timeout:           connectTimeout,
	}

	client, err = ssh.Dial("tcp", addr, clientCfg)
	return client, observedFP, observedKeyType, hostKeyMatched, mismatch, err
}

func (f *SSHSessionFactory) Dial(host string, port int, authType string, cfg auth.CredentialConfig, connectTimeout time.Duration) (*ssh.Client, string, error) {
	normalizedHost := strings.TrimSpace(host)
	if normalizedHost == "" {
		return nil, "", errors.New("SSH host is required")
	}
	if port <= 0 || port > 65535 {
		port = 22
	}
	if err := f.AssertHostAllowed(normalizedHost); err != nil {
		return nil, "", err
	}
	user := strings.TrimSpace(cfg.Username)
	if user == "" {
		return nil, "", errors.New("SSH username is required")
	}
	if connectTimeout <= 0 {
		connectTimeout = 10 * time.Second
	}

	var methods []ssh.AuthMethod
	switch authType {
	case "SSH_PRIVATE_KEY":
		if strings.TrimSpace(cfg.PrivateKey) == "" {
			return nil, "", errors.New("SSH private key is required")
		}
		var signer ssh.Signer
		var err error
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.PrivateKey), []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cfg.PrivateKey))
		}
		if err != nil {
			return nil, "", fmt.Errorf("invalid SSH private key: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	case "SSH_PASSWORD":
		if strings.TrimSpace(cfg.Password) == "" {
			return nil, "", errors.New("SSH password is required")
		}
		methods = append(methods, ssh.Password(cfg.Password))
	default:
		return nil, "", fmt.Errorf("unsupported SSH auth type: %s", authType)
	}

	expectedNorm := normalizeFingerprint(cfg.HostKeyFingerprint)
	addr := net.JoinHostPort(normalizedHost, strconv.Itoa(port))

	client, fp, keyType, hostKeyMatched, mismatch, err := f.dialWithAlgos(addr, user, methods, expectedNorm, preferredHostKeyAlgos, connectTimeout)
	if err == nil {
		return client, fp, nil
	}
	if expectedNorm == "" || !mismatch || hostKeyMatched {
		return nil, fp, err
	}

	seen := []string{fmt.Sprintf("%s (%s)", fp, keyType)}
	for _, candidate := range fallbackHostKeyCandidates {
		if candidate.keyType == keyType {
			continue
		}
		client2, fp2, keyType2, matched2, mismatch2, err2 := f.dialWithAlgos(addr, user, methods, expectedNorm, candidate.algos, connectTimeout)
		if err2 == nil {
			return client2, fp2, nil
		}
		if matched2 {
			return nil, fp2, err2
		}
		if mismatch2 && fp2 != "" {
			seen = append(seen, fmt.Sprintf("%s (%s)", fp2, keyType2))
		}
	}

	return nil, fp, fmt.Errorf("SSH host key fingerprint mismatch! Expected %s but got %s", expectedNorm, strings.Join(seen, ", "))
}

func (f *SSHSessionFactory) TestConnection(host string, port int, authType string, cfg auth.CredentialConfig) (SSHConnectionTestResult, error) {
	client, fp, err := f.Dial(host, port, authType, cfg, 10*time.Second)
	if err != nil {
		return SSHConnectionTestResult{}, err
	}
	defer client.Close()
	return SSHConnectionTestResult{
		HostKeyFingerprint: fp,
		ServerVersion:      string(client.ServerVersion()),
	}, nil
}

// ComputeSHA256Fingerprint formats an SSH public key as "SHA256:<base64-nopad>".
func ComputeSHA256Fingerprint(key ssh.PublicKey) string {
	if key == nil {
		return "unknown"
	}
	sum := sha256.Sum256(key.Marshal())
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

func normalizeFingerprint(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.TrimPrefix(trimmed, "SHA256:")
	trimmed = strings.ReplaceAll(trimmed, "=", "")
	return "SHA256:" + trimmed
}

// SSHExecutor executes ExecutorType.SSH_SHELL jobs.
type SSHExecutor struct {
	queries           *db.Queries
	credentialResolve *auth.CredentialResolver
	sessionFactory    *SSHSessionFactory
	defaultTimeoutSec int
	maxTimeoutSec     int
	maxOutputBytes    int
}

func NewSSHExecutor(queries *db.Queries, resolver *auth.CredentialResolver, factory *SSHSessionFactory, cfg config.Config) *SSHExecutor {
	maxTimeout := cfg.ShellMaxTimeoutSec
	if maxTimeout <= 0 {
		maxTimeout = 600
	}
	maxOutput := cfg.ShellMaxOutputByte
	if maxOutput < 1024 {
		maxOutput = 16384
	}
	defaultTimeout := cfg.DefaultTimeoutSec
	if defaultTimeout <= 0 {
		defaultTimeout = 30
	}
	return &SSHExecutor{
		queries:           queries,
		credentialResolve: resolver,
		sessionFactory:    factory,
		defaultTimeoutSec: defaultTimeout,
		maxTimeoutSec:     maxTimeout,
		maxOutputBytes:    maxOutput,
	}
}

func (e *SSHExecutor) Type() string {
	return "SSH_SHELL"
}

func (e *SSHExecutor) Execute(ctx context.Context, execCtx ExecutionContext) ExecutionResult {
	job := execCtx.Job
	var target SSHTargetConfig
	if err := json.Unmarshal([]byte(job.TargetConfig), &target); err != nil {
		return Failed(nil, "", "Invalid SSH target_config JSON: "+err.Error(), false)
	}
	if strings.TrimSpace(target.Host) == "" {
		return Failed(nil, "", "SSH host is required", false)
	}
	if strings.TrimSpace(target.Command) == "" {
		return Failed(nil, "", "SSH command is required", false)
	}
	if !job.CredentialID.Valid || strings.TrimSpace(job.CredentialID.String) == "" {
		return Failed(nil, "", "An SSH credential is required for SSH_SHELL jobs", false)
	}

	cred, err := e.queries.GetCredentialByID(ctx, job.CredentialID.String)
	if err != nil {
		return Failed(nil, "", "Credential not found: "+job.CredentialID.String, false)
	}
	if cred.AuthType != "SSH_PRIVATE_KEY" && cred.AuthType != "SSH_PASSWORD" {
		return Failed(nil, "", "SSH_SHELL requires SSH_PRIVATE_KEY or SSH_PASSWORD credential (got "+cred.AuthType+")", false)
	}

	credCfg, err := e.credentialResolve.DecryptConfig(cred)
	if err != nil {
		return Failed(nil, "", "Failed to decrypt SSH credential: "+err.Error(), false)
	}

	configuredTimeout := int(job.TimeoutSec)
	if configuredTimeout <= 0 {
		configuredTimeout = e.defaultTimeoutSec
	}
	timeoutSec := configuredTimeout
	if timeoutSec > e.maxTimeoutSec {
		timeoutSec = e.maxTimeoutSec
	}
	connectTimeout := time.Duration(timeoutSec) * time.Second
	if connectTimeout > 15*time.Second {
		connectTimeout = 15 * time.Second
	}

	workingDir := ""
	if target.WorkingDir != nil {
		workingDir = *target.WorkingDir
	}
	effectiveCmd, err := BuildSSHCommand(workingDir, target.Command, target.CommandMode)
	if err != nil {
		return Failed(nil, "", err.Error(), false)
	}

	client, _, err := e.sessionFactory.Dial(target.Host, target.Port, cred.AuthType, credCfg, connectTimeout)
	if err != nil {
		retryable := !strings.Contains(err.Error(), "fingerprint mismatch")
		return Failed(nil, "", "SSH error: "+err.Error(), retryable)
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return Failed(nil, "", "SSH session error: "+err.Error(), true)
	}
	defer session.Close()

	buf := &boundedBuffer{maxBytes: e.maxOutputBytes}
	session.Stdout = buf
	session.Stderr = buf

	done := make(chan error, 1)
	go func() {
		done <- session.Run(effectiveCmd)
	}()

	timer := time.NewTimer(time.Duration(timeoutSec) * time.Second)
	defer timer.Stop()

	select {
	case err := <-done:
		output := buf.String()
		if err == nil {
			return Succeeded(int32Ptr(0), output)
		}
		var exitErr *ssh.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitStatus()
			return Failed(int32Ptr(code), output, fmt.Sprintf("SSH command exited with code %d", code), false)
		}
		return Failed(nil, output, "SSH error: "+err.Error(), true)
	case <-timer.C:
		_ = session.Close()
		_ = client.Close()
		<-done
		return Timeout(buf.String(), fmt.Sprintf("SSH command timed out after %ds", timeoutSec))
	case <-ctx.Done():
		_ = session.Close()
		_ = client.Close()
		<-done
		return Failed(nil, buf.String(), "SSH execution cancelled", false)
	}
}

// BuildSSHCommand wraps inline scripts via POSIX heredoc and safely quotes workingDir.
func BuildSSHCommand(workingDir, command, commandMode string) (string, error) {
	var body string
	if strings.EqualFold(commandMode, "SCRIPT") {
		body = wrapInlineScript(command)
	} else {
		body = strings.TrimSpace(command)
	}
	wd := strings.TrimSpace(workingDir)
	if wd == "" {
		return body, nil
	}
	if strings.ContainsAny(wd, "\n\r\x00") {
		return "", errors.New("working directory must not contain control characters")
	}
	quoted := "'" + strings.ReplaceAll(wd, "'", "'\\''") + "'"
	return "cd " + quoted + " && " + body, nil
}

func wrapInlineScript(raw string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	interpreter := detectInterpreter(norm)
	delim := "LUIX_SCRIPT_EOF"
	suffix := 1
	for strings.Contains(norm, delim) {
		delim = fmt.Sprintf("LUIX_SCRIPT_EOF_%d", suffix)
		suffix++
	}
	var sb strings.Builder
	sb.WriteString(interpreter)
	sb.WriteString(" -s <<'")
	sb.WriteString(delim)
	sb.WriteString("'\n")
	sb.WriteString(norm)
	if !strings.HasSuffix(norm, "\n") {
		sb.WriteByte('\n')
	}
	sb.WriteString(delim)
	return sb.String()
}

func detectInterpreter(script string) string {
	first := script
	if idx := strings.IndexByte(script, '\n'); idx >= 0 {
		first = script[:idx]
	}
	first = strings.TrimSpace(first)
	if strings.HasPrefix(first, "#!") {
		shebang := strings.TrimSpace(strings.TrimPrefix(first, "#!"))
		if shebang == "/bin/sh" || shebang == "/usr/bin/env sh" || strings.HasSuffix(shebang, "/sh") {
			return "sh"
		}
	}
	return "bash"
}

type boundedBuffer struct {
	mu        sync.Mutex
	maxBytes  int
	buf       bytes.Buffer
	truncated bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rem := b.maxBytes - b.buf.Len()
	if rem > 0 {
		toWrite := len(p)
		if toWrite > rem {
			toWrite = rem
			b.truncated = true
		}
		_, _ = b.buf.Write(p[:toWrite])
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() == 0 {
		return ""
	}
	text := b.buf.String()
	if b.truncated {
		return text + "\n...[truncated]"
	}
	return text
}

var _ io.Writer = (*boundedBuffer)(nil)
