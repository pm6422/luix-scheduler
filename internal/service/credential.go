package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/id"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/model"
)

type CredentialView struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	AuthType      string    `json:"authType"`
	Description   *string   `json:"description"`
	MaskedSummary string    `json:"maskedSummary"`
	UsageCount    int64     `json:"usageCount"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type CredentialForm struct {
	ID                 string `json:"id,omitempty"`
	Name               string `json:"name"`
	AuthType           string `json:"authType"`
	Description        string `json:"description,omitempty"`
	HeaderName         string `json:"headerName,omitempty"`
	APIKey             string `json:"apiKey,omitempty"`
	Token              string `json:"token,omitempty"`
	Username           string `json:"username,omitempty"`
	Password           string `json:"password,omitempty"`
	Secret             string `json:"secret,omitempty"`
	TokenURL           string `json:"tokenUrl,omitempty"`
	ClientID           string `json:"clientId,omitempty"`
	ClientSecret       string `json:"clientSecret,omitempty"`
	Scope              string `json:"scope,omitempty"`
	Resource           string `json:"resource,omitempty"`
	PrivateKey         string `json:"privateKey,omitempty"`
	Passphrase         string `json:"passphrase,omitempty"`
	HostKeyFingerprint string `json:"hostKeyFingerprint,omitempty"`
	HasStoredSecret    bool   `json:"hasStoredSecret"`
}

type CredentialTestResult struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	HTTPStatus *int   `json:"httpStatus"`
	DurationMs int64  `json:"durationMs"`
}

type CredentialService struct {
	queries        *db.Queries
	resolver       *auth.CredentialResolver
	oauth2         *auth.OAuth2TokenManager
	sshFactory     *executor.SSHSessionFactory
	testHTTPClient *http.Client
}

func NewCredentialService(
	queries *db.Queries,
	resolver *auth.CredentialResolver,
	oauth2 *auth.OAuth2TokenManager,
	sshFactory *executor.SSHSessionFactory,
) *CredentialService {
	return &CredentialService{
		queries:        queries,
		resolver:       resolver,
		oauth2:         oauth2,
		sshFactory:     sshFactory,
		testHTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *CredentialService) ListAllViews(ctx context.Context) ([]CredentialView, error) {
	creds, err := s.queries.ListCredentialsOrderByName(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CredentialView, 0, len(creds))
	for _, c := range creds {
		usage, _ := s.queries.CountJobsByCredentialID(ctx, model.PgText(c.ID))
		summary := "No Auth"
		if c.AuthType != "NONE" {
			summary = s.resolver.BuildMaskedSummary(c)
		}
		out = append(out, CredentialView{
			ID:            c.ID,
			Name:          c.Name,
			AuthType:      c.AuthType,
			Description:   model.PgTextPtr(c.Description),
			MaskedSummary: summary,
			UsageCount:    usage,
			UpdatedAt:     c.UpdatedAt,
		})
	}
	return out, nil
}

func (s *CredentialService) GetByID(ctx context.Context, credID string) (db.AuthCredential, error) {
	c, err := s.queries.GetCredentialByID(ctx, credID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.AuthCredential{}, web.Invalid("Credential not found: %s", credID)
	}
	return c, err
}

func (s *CredentialService) ToEditForm(ctx context.Context, credID string) (CredentialForm, error) {
	cred, err := s.GetByID(ctx, credID)
	if err != nil {
		return CredentialForm{}, err
	}
	cfg, err := s.resolver.DecryptConfig(cred)
	if err != nil {
		return CredentialForm{}, err
	}
	header := cfg.HeaderName
	if strings.TrimSpace(header) == "" {
		header = "X-API-Key"
	}
	return CredentialForm{
		ID:                 cred.ID,
		Name:               cred.Name,
		AuthType:           cred.AuthType,
		Description:        model.PgTextString(cred.Description),
		HeaderName:         header,
		Username:           cfg.Username,
		TokenURL:           cfg.TokenURL,
		ClientID:           cfg.ClientID,
		Scope:              cfg.Scope,
		Resource:           cfg.Resource,
		HostKeyFingerprint: cfg.HostKeyFingerprint,
		HasStoredSecret:    hasSecret(cred.AuthType, cfg),
	}, nil
}

func (s *CredentialService) Create(ctx context.Context, form CredentialForm) (db.AuthCredential, error) {
	if err := s.validateForm(ctx, form, ""); err != nil {
		return db.AuthCredential{}, err
	}
	cfg, err := buildCredentialConfig(form, nil)
	if err != nil {
		return db.AuthCredential{}, err
	}
	enc, err := s.resolver.EncryptConfig(cfg)
	if err != nil {
		return db.AuthCredential{}, err
	}
	now := time.Now().UTC()
	return s.queries.UpsertCredential(ctx, db.UpsertCredentialParams{
		ID:              id.NextIDString(),
		Name:            strings.TrimSpace(form.Name),
		AuthType:        strings.ToUpper(strings.TrimSpace(form.AuthType)),
		ConfigEncrypted: enc,
		Description:     model.PgText(strings.TrimSpace(form.Description)),
		CreatedAt:       now,
		UpdatedAt:       now,
	})
}

func (s *CredentialService) Update(ctx context.Context, credID string, form CredentialForm) (db.AuthCredential, error) {
	existing, err := s.GetByID(ctx, credID)
	if err != nil {
		return db.AuthCredential{}, err
	}
	if err := s.validateForm(ctx, form, credID); err != nil {
		return db.AuthCredential{}, err
	}
	var prev *auth.CredentialConfig
	if existing.AuthType == strings.ToUpper(strings.TrimSpace(form.AuthType)) {
		if cfg, err := s.resolver.DecryptConfig(existing); err == nil {
			prev = &cfg
		}
	}
	merged, err := buildCredentialConfig(form, prev)
	if err != nil {
		return db.AuthCredential{}, err
	}
	enc, err := s.resolver.EncryptConfig(merged)
	if err != nil {
		return db.AuthCredential{}, err
	}
	saved, err := s.queries.UpsertCredential(ctx, db.UpsertCredentialParams{
		ID:              existing.ID,
		Name:            strings.TrimSpace(form.Name),
		AuthType:        strings.ToUpper(strings.TrimSpace(form.AuthType)),
		ConfigEncrypted: enc,
		Description:     model.PgText(strings.TrimSpace(form.Description)),
		CreatedAt:       existing.CreatedAt,
		UpdatedAt:       time.Now().UTC(),
	})
	if err != nil {
		return db.AuthCredential{}, err
	}
	s.oauth2.Evict(credID)
	return saved, nil
}

func (s *CredentialService) Delete(ctx context.Context, credID string) error {
	usage, err := s.queries.CountJobsByCredentialID(ctx, model.PgText(credID))
	if err != nil {
		return err
	}
	if usage > 0 {
		return web.Conflict("Credential is still referenced by %d job(s)", usage)
	}
	s.oauth2.Evict(credID)
	return s.queries.DeleteCredentialByID(ctx, credID)
}

func (s *CredentialService) TestCredential(ctx context.Context, credID, testURL string) (CredentialTestResult, error) {
	cred, err := s.GetByID(ctx, credID)
	if err != nil {
		return CredentialTestResult{}, err
	}
	start := time.Now()

	if cred.AuthType == "SSH_PRIVATE_KEY" || cred.AuthType == "SSH_PASSWORD" {
		return s.testSSH(ctx, cred, testURL, start), nil
	}

	headers := make(map[string]string)
	if cred.AuthType == "OAUTH2_CLIENT_CREDENTIALS" {
		cfg, err := s.resolver.DecryptConfig(cred)
		if err != nil {
			return CredentialTestResult{Success: false, Message: err.Error(), DurationMs: time.Since(start).Milliseconds()}, nil
		}
		fresh, err := s.oauth2.FetchFreshToken(ctx, cred.ID, cfg)
		if err != nil {
			return CredentialTestResult{Success: false, Message: "Failed to resolve credential: " + err.Error(), DurationMs: time.Since(start).Milliseconds()}, nil
		}
		headers["Authorization"] = "Bearer " + fresh.AccessToken
		if strings.TrimSpace(testURL) == "" {
			elapsed := time.Since(start).Milliseconds()
			return CredentialTestResult{
				Success:    true,
				Message:    fmt.Sprintf("OAuth2 token acquired (expires in %ds, %dms, token: %s)", fresh.ExpiresInSeconds, elapsed, auth.MaskSecret(fresh.AccessToken)),
				DurationMs: elapsed,
			}, nil
		}
	} else {
		resolved, err := s.resolver.ResolveHeaders(ctx, cred, &auth.SigningRequestContext{Method: "GET", URL: testURL})
		if err != nil {
			return CredentialTestResult{Success: false, Message: "Failed to resolve credential: " + err.Error(), DurationMs: time.Since(start).Milliseconds()}, nil
		}
		headers = resolved
	}

	if strings.TrimSpace(testURL) == "" {
		elapsed := time.Since(start).Milliseconds()
		msg := fmt.Sprintf("Resolved %d authentication header(s) locally.", len(headers))
		if cred.AuthType == "HMAC_SHA256" {
			msg = "HMAC-SHA256 secret decrypted and sample signature generated locally."
		}
		return CredentialTestResult{Success: true, Message: msg, DurationMs: elapsed}, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(testURL), nil)
	if err != nil {
		return CredentialTestResult{Success: false, Message: err.Error(), DurationMs: time.Since(start).Milliseconds()}, nil
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.testHTTPClient.Do(req)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return CredentialTestResult{Success: false, Message: "Request failed: " + err.Error(), DurationMs: elapsed}, nil
	}
	defer resp.Body.Close()

	code := resp.StatusCode
	ok := code >= 200 && code < 400
	msg := fmt.Sprintf("HTTP %d in %dms", code, elapsed)
	return CredentialTestResult{Success: ok, Message: msg, HTTPStatus: &code, DurationMs: elapsed}, nil
}

func (s *CredentialService) testSSH(ctx context.Context, cred db.AuthCredential, target string, start time.Time) CredentialTestResult {
	cfg, err := s.resolver.DecryptConfig(cred)
	if err != nil || !hasSecret(cred.AuthType, cfg) {
		return CredentialTestResult{Success: false, Message: "Stored SSH credential is missing its secret.", DurationMs: time.Since(start).Milliseconds()}
	}
	cleaned := strings.TrimSpace(target)
	if cleaned == "" {
		return CredentialTestResult{Success: true, Message: "SSH credential decrypted successfully. Enter host[:port] to test live SSH handshake.", DurationMs: time.Since(start).Milliseconds()}
	}
	cleaned = strings.TrimPrefix(cleaned, "ssh://")
	host := cleaned
	port := 22
	if idx := strings.LastIndexByte(cleaned, ':'); idx > 0 && idx < len(cleaned)-1 {
		host = strings.TrimSpace(cleaned[:idx])
		if p, err := strconv.Atoi(strings.TrimSpace(cleaned[idx+1:])); err == nil {
			port = p
		}
	}
	res, err := s.sshFactory.TestConnection(ctx, host, port, cred.AuthType, cfg)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return CredentialTestResult{Success: false, Message: "SSH connection failed: " + err.Error(), DurationMs: elapsed}
	}
	zero := 0
	return CredentialTestResult{
		Success:    true,
		Message:    fmt.Sprintf("SSH connected to %s:%d in %dms | Host Key: %s (%s)", host, port, elapsed, res.HostKeyFingerprint, res.ServerVersion),
		HTTPStatus: &zero,
		DurationMs: elapsed,
	}
}

func (s *CredentialService) validateForm(ctx context.Context, form CredentialForm, excludeID string) error {
	name := strings.TrimSpace(form.Name)
	if name == "" {
		return web.Invalid("Credential name is required")
	}
	if strings.TrimSpace(form.AuthType) == "" {
		return web.Invalid("Auth type is required")
	}
	var dup bool
	var err error
	if excludeID == "" {
		dup, err = s.queries.CredentialExistsByName(ctx, name)
	} else {
		dup, err = s.queries.CredentialExistsByNameAndIDNot(ctx, db.CredentialExistsByNameAndIDNotParams{Name: name, ID: excludeID})
	}
	if err != nil {
		return err
	}
	if dup {
		return web.Invalid("Credential name '%s' already exists", name)
	}
	return nil
}

func buildCredentialConfig(form CredentialForm, prev *auth.CredentialConfig) (auth.CredentialConfig, error) {
	authType := strings.ToUpper(strings.TrimSpace(form.AuthType))
	var cfg auth.CredentialConfig

	pick := func(incoming, existing string) string {
		if strings.TrimSpace(incoming) != "" {
			return strings.TrimSpace(incoming)
		}
		return existing
	}

	switch authType {
	case "NONE":
	case "API_KEY":
		header := strings.TrimSpace(form.HeaderName)
		if header == "" {
			header = "X-API-Key"
		}
		existing := ""
		if prev != nil {
			existing = prev.APIKey
		}
		apiKey := pick(form.APIKey, existing)
		if apiKey == "" {
			return cfg, web.Invalid("API key is required")
		}
		cfg.HeaderName = header
		cfg.APIKey = apiKey
	case "BEARER_TOKEN":
		existing := ""
		if prev != nil {
			existing = prev.Token
		}
		tok := pick(form.Token, existing)
		if tok == "" {
			return cfg, web.Invalid("Bearer token is required")
		}
		cfg.Token = tok
	case "BASIC_AUTH":
		if strings.TrimSpace(form.Username) == "" {
			return cfg, web.Invalid("Username is required")
		}
		existing := ""
		if prev != nil {
			existing = prev.Password
		}
		pass := pick(form.Password, existing)
		if pass == "" {
			return cfg, web.Invalid("Password is required")
		}
		cfg.Username = strings.TrimSpace(form.Username)
		cfg.Password = pass
	case "HMAC_SHA256":
		existing := ""
		if prev != nil {
			existing = prev.Secret
		}
		secret := pick(form.Secret, existing)
		if secret == "" {
			return cfg, web.Invalid("HMAC secret is required")
		}
		cfg.Secret = secret
	case "OAUTH2_CLIENT_CREDENTIALS":
		tokenURL := strings.TrimSpace(form.TokenURL)
		if tokenURL == "" {
			return cfg, web.Invalid("Token URL is required")
		}
		u, err := url.Parse(tokenURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return cfg, web.Invalid("Token URL must be a valid http:// or https:// URL")
		}
		if strings.TrimSpace(form.ClientID) == "" {
			return cfg, web.Invalid("Client ID is required")
		}
		existing := ""
		if prev != nil {
			existing = prev.ClientSecret
		}
		clientSecret := pick(form.ClientSecret, existing)
		if clientSecret == "" {
			return cfg, web.Invalid("Client secret is required")
		}
		cfg.TokenURL = tokenURL
		cfg.ClientID = strings.TrimSpace(form.ClientID)
		cfg.ClientSecret = clientSecret
		cfg.Scope = strings.TrimSpace(form.Scope)
		cfg.Resource = strings.TrimSpace(form.Resource)
	case "SSH_PRIVATE_KEY":
		if strings.TrimSpace(form.Username) == "" {
			return cfg, web.Invalid("SSH username is required")
		}
		existingKey, existingPass := "", ""
		if prev != nil {
			existingKey = prev.PrivateKey
			if strings.TrimSpace(form.PrivateKey) == "" { // a new key does not share the old passphrase
				existingPass = prev.Passphrase
			}
		}
		privKey := pick(form.PrivateKey, existingKey)
		if privKey == "" {
			return cfg, web.Invalid("SSH private key is required")
		}
		cfg.Username = strings.TrimSpace(form.Username)
		cfg.PrivateKey = privKey
		cfg.Passphrase = pick(form.Passphrase, existingPass)
		cfg.HostKeyFingerprint = strings.TrimSpace(form.HostKeyFingerprint)
	case "SSH_PASSWORD":
		if strings.TrimSpace(form.Username) == "" {
			return cfg, web.Invalid("SSH username is required")
		}
		existingPass := ""
		if prev != nil {
			existingPass = prev.Password
		}
		pass := pick(form.Password, existingPass)
		if pass == "" {
			return cfg, web.Invalid("SSH password is required")
		}
		cfg.Username = strings.TrimSpace(form.Username)
		cfg.Password = pass
		cfg.HostKeyFingerprint = strings.TrimSpace(form.HostKeyFingerprint)
	default:
		return cfg, web.Invalid("Unsupported auth type: %s", authType)
	}
	return cfg, nil
}

func hasSecret(authType string, cfg auth.CredentialConfig) bool {
	switch authType {
	case "API_KEY":
		return strings.TrimSpace(cfg.APIKey) != ""
	case "BEARER_TOKEN":
		return strings.TrimSpace(cfg.Token) != ""
	case "BASIC_AUTH", "SSH_PASSWORD":
		return strings.TrimSpace(cfg.Password) != ""
	case "HMAC_SHA256":
		return strings.TrimSpace(cfg.Secret) != ""
	case "OAUTH2_CLIENT_CREDENTIALS":
		return strings.TrimSpace(cfg.ClientSecret) != ""
	case "SSH_PRIVATE_KEY":
		return strings.TrimSpace(cfg.PrivateKey) != ""
	default:
		return false
	}
}
