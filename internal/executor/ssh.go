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
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pm6422/luix-go/crypto"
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
	ctx context.Context,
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
	}

	client, err = dialSSH(ctx, addr, clientCfg, connectTimeout)
	return client, observedFP, observedKeyType, hostKeyMatched, mismatch, err
}

// dialSSH connects and authenticates within timeout. ssh.Dial only limits the TCP connect, so a
// server that accepts the connection but never answers would block it forever.
func dialSSH(ctx context.Context, addr string, cfg *ssh.ClientConfig, timeout time.Duration) (*ssh.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if !stop() {
		_ = conn.Close()
		return nil, fmt.Errorf("SSH handshake with %s did not finish: %w", addr, ctx.Err())
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func (f *SSHSessionFactory) Dial(ctx context.Context, host string, port int, authType string, cfg auth.CredentialConfig, connectTimeout time.Duration) (*ssh.Client, string, error) {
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

	client, fp, keyType, hostKeyMatched, mismatch, err := f.dialWithAlgos(ctx, addr, user, methods, expectedNorm, preferredHostKeyAlgos, connectTimeout)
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
		client2, fp2, keyType2, matched2, mismatch2, err2 := f.dialWithAlgos(ctx, addr, user, methods, expectedNorm, candidate.algos, connectTimeout)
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

func (f *SSHSessionFactory) TestConnection(ctx context.Context, host string, port int, authType string, cfg auth.CredentialConfig) (SSHConnectionTestResult, error) {
	client, fp, err := f.Dial(ctx, host, port, authType, cfg, 10*time.Second)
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

// ResolvedEnvVar is a decrypted, validated environment variable ready to inject into an SSH session.
type ResolvedEnvVar struct {
	Name     string
	Value    string
	IsSecret bool
}

var envNameRegexp = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// IsValidEnvName reports whether name is a valid POSIX shell environment variable identifier.
func IsValidEnvName(name string) bool {
	return envNameRegexp.MatchString(name)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// SSHExecutor executes ExecutorType.SSH_SHELL jobs.
type SSHExecutor struct {
	queries           *db.Queries
	credentialResolve *auth.CredentialResolver
	sessionFactory    *SSHSessionFactory
	crypto            *crypto.AesGcmCrypto
	defaultTimeoutSec int
	maxTimeoutSec     int
	maxOutputBytes    int
}

func NewSSHExecutor(
	queries *db.Queries,
	resolver *auth.CredentialResolver,
	factory *SSHSessionFactory,
	aesCrypto *crypto.AesGcmCrypto,
	cfg config.Config,
) *SSHExecutor {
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
		crypto:            aesCrypto,
		defaultTimeoutSec: defaultTimeout,
		maxTimeoutSec:     cfg.SSHTimeoutLimit(),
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

	envVars, secrets, err := e.resolveEnvBindings(ctx, target.Env)
	if err != nil {
		return Failed(nil, "", "Failed to resolve environment variables: "+err.Error(), false)
	}

	workingDir := ""
	if target.WorkingDir != nil {
		workingDir = *target.WorkingDir
	}
	remoteCmd, stdinPayload, err := BuildSSHInvocation(workingDir, target.Command, target.CommandMode, envVars)
	if err != nil {
		return Failed(nil, "", RedactSecrets(err.Error(), secrets), false)
	}

	client, _, err := e.sessionFactory.Dial(ctx, target.Host, target.Port, cred.AuthType, credCfg, connectTimeout)
	if err != nil {
		retryable := !strings.Contains(err.Error(), "fingerprint mismatch")
		return Failed(nil, "", RedactSecrets("SSH error: "+err.Error(), secrets), retryable)
	}
	defer client.Close()

	// Closing the connection unblocks both NewSession and Run when time is up or the run is cancelled.
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	stop := context.AfterFunc(cmdCtx, func() { _ = client.Close() })
	defer stop()

	buf := &boundedBuffer{maxBytes: e.maxOutputBytes}
	session, err := client.NewSession()
	if err == nil {
		defer session.Close()
		session.Stdout = buf
		session.Stderr = buf
		if stdinPayload != "" {
			session.Stdin = strings.NewReader(stdinPayload)
		}
		err = session.Run(remoteCmd)
	}

	output := RedactSecrets(buf.String(), secrets)
	if err == nil {
		return Succeeded(int32Ptr(0), output)
	}
	var exitErr *ssh.ExitError
	switch {
	case errors.As(err, &exitErr):
		code := exitErr.ExitStatus()
		return Failed(int32Ptr(code), output, fmt.Sprintf("SSH command exited with code %d", code), false)
	case ctx.Err() != nil:
		return Failed(nil, output, "SSH execution cancelled", false)
	case cmdCtx.Err() != nil:
		return Timeout(output, fmt.Sprintf("SSH command timed out after %ds", timeoutSec))
	default:
		return Failed(nil, output, RedactSecrets("SSH error: "+err.Error(), secrets), true)
	}
}

func (e *SSHExecutor) resolveEnvBindings(ctx context.Context, bindings []SSHEnvBinding) ([]ResolvedEnvVar, []string, error) {
	if len(bindings) == 0 {
		return nil, nil, nil
	}

	seenIDs := make(map[string]struct{})
	var ids []string
	for _, b := range bindings {
		src := strings.ToUpper(strings.TrimSpace(b.Source))
		if src == "VARIABLE" {
			vid := strings.TrimSpace(b.VariableID)
			if vid == "" {
				return nil, nil, fmt.Errorf("variable binding '%s' is missing variableId", strings.TrimSpace(b.Name))
			}
			if _, ok := seenIDs[vid]; !ok {
				seenIDs[vid] = struct{}{}
				ids = append(ids, vid)
			}
		}
	}

	varsByID := make(map[string]db.AppVariable, len(ids))
	if len(ids) > 0 {
		if e.crypto == nil {
			return nil, nil, errors.New("encryption key is not configured for resolving variables")
		}
		rows, err := e.queries.ListVariablesByIDs(ctx, ids)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			varsByID[row.ID] = row
		}
	}

	resolved := make([]ResolvedEnvVar, 0, len(bindings))
	var secrets []string
	for _, b := range bindings {
		name := strings.TrimSpace(b.Name)
		if !IsValidEnvName(name) {
			return nil, nil, fmt.Errorf("invalid environment variable name '%s'", name)
		}
		src := strings.ToUpper(strings.TrimSpace(b.Source))
		switch src {
		case "VARIABLE":
			vid := strings.TrimSpace(b.VariableID)
			row, ok := varsByID[vid]
			if !ok {
				return nil, nil, fmt.Errorf("variable not found: %s", vid)
			}
			plain, err := e.crypto.Decrypt(row.ValueEncrypted)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to decrypt variable '%s': %w", row.Name, err)
			}
			if strings.ContainsRune(plain, '\x00') {
				return nil, nil, fmt.Errorf("variable '%s' contains a NUL byte", row.Name)
			}
			resolved = append(resolved, ResolvedEnvVar{
				Name:     name,
				Value:    plain,
				IsSecret: row.IsSecret,
			})
			if row.IsSecret {
				secrets = append(secrets, plain)
			}
		case "INLINE":
			if strings.ContainsRune(b.Value, '\x00') {
				return nil, nil, fmt.Errorf("environment variable '%s' contains a NUL byte", name)
			}
			resolved = append(resolved, ResolvedEnvVar{
				Name:     name,
				Value:    b.Value,
				IsSecret: false,
			})
		default:
			return nil, nil, fmt.Errorf("unsupported environment variable source '%s' for '%s'", b.Source, name)
		}
	}

	return resolved, secrets, nil
}

const evalStdin = ` -c 'eval "$(cat)" </dev/null'`

// BuildSSHInvocation builds the remote command and optional stdin payload.
// Environment variables and inline scripts are sent via stdin so secrets never appear in argv / ps output.
// The shell reads all of it before it runs anything and gives the commands an empty stdin; with "bash -s", a
// command that reads stdin (ssh, ffmpeg, cat) would swallow the rest of the script and the run still succeed.
func BuildSSHInvocation(workingDir, command, commandMode string, envVars []ResolvedEnvVar) (string, string, error) {
	cdPrefix := ""
	wd := strings.TrimSpace(workingDir)
	if wd != "" {
		if strings.ContainsAny(wd, "\n\r\x00") {
			return "", "", errors.New("working directory must not contain control characters")
		}
		cdPrefix = "cd " + shellSingleQuote(wd) + " && "
	}

	var exportBuf strings.Builder
	for _, ev := range envVars {
		if !IsValidEnvName(ev.Name) {
			return "", "", fmt.Errorf("invalid environment variable name '%s'", ev.Name)
		}
		if strings.ContainsRune(ev.Value, '\x00') {
			return "", "", fmt.Errorf("environment variable '%s' contains a NUL byte", ev.Name)
		}
		exportBuf.WriteString("export ")
		exportBuf.WriteString(ev.Name)
		exportBuf.WriteByte('=')
		exportBuf.WriteString(shellSingleQuote(ev.Value))
		exportBuf.WriteByte('\n')
	}

	if strings.EqualFold(commandMode, "SCRIPT") {
		norm := strings.ReplaceAll(strings.ReplaceAll(command, "\r\n", "\n"), "\r", "\n")
		interpreter := detectInterpreter(norm)
		if !strings.HasSuffix(norm, "\n") {
			norm += "\n"
		}
		return cdPrefix + interpreter + evalStdin, exportBuf.String() + norm, nil
	}

	trimmedCmd := strings.TrimSpace(command)
	if len(envVars) > 0 {
		return cdPrefix + "sh" + evalStdin, exportBuf.String() + trimmedCmd + "\n", nil
	}
	return cdPrefix + trimmedCmd, "", nil
}

// RedactSecrets masks raw and URL-encoded occurrences of secret values (len >= 4) with "***".
func RedactSecrets(text string, secrets []string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	seen := make(map[string]struct{}, len(secrets)*2)
	tokens := make([]string, 0, len(secrets)*2)
	addToken := func(tok string) {
		if len(tok) < 4 {
			return
		}
		if _, ok := seen[tok]; ok {
			return
		}
		seen[tok] = struct{}{}
		tokens = append(tokens, tok)
	}
	for _, s := range secrets {
		addToken(s)
		if escaped := url.QueryEscape(s); escaped != s {
			addToken(escaped)
		}
	}
	if len(tokens) == 0 {
		return text
	}
	sort.Slice(tokens, func(i, j int) bool {
		return len(tokens[i]) > len(tokens[j])
	})
	out := text
	for _, tok := range tokens {
		out = strings.ReplaceAll(out, tok, "***")
	}
	return out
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
		// The byte limit may have cut the last character in half.
		for range utf8.UTFMax - 1 {
			if r, size := utf8.DecodeLastRuneInString(text); r != utf8.RuneError || size != 1 {
				break
			}
			text = text[:len(text)-1]
		}
		return text + "\n...[truncated]"
	}
	return text
}

var _ io.Writer = (*boundedBuffer)(nil)
