package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-scheduler/internal/db"
)

const defaultAPIKeyHeader = "X-API-Key"

// CredentialConfig matches Java com.luixtech.scheduler.auth.CredentialConfig JSON payload.
type CredentialConfig struct {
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
}

// CredentialResolver decrypts stored credentials and resolves outbound HTTP auth headers.
type CredentialResolver struct {
	crypto *crypto.AesGcmCrypto
	oauth2 *OAuth2TokenManager
}

func NewCredentialResolver(c *crypto.AesGcmCrypto, oauth2 *OAuth2TokenManager) *CredentialResolver {
	return &CredentialResolver{crypto: c, oauth2: oauth2}
}

// Crypto exposes the AES-GCM cipher used for encrypting/decrypting stored secrets.
func (r *CredentialResolver) Crypto() *crypto.AesGcmCrypto {
	if r == nil {
		return nil
	}
	return r.crypto
}

func (r *CredentialResolver) EncryptConfig(cfg CredentialConfig) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return r.crypto.Encrypt(string(raw))
}

func (r *CredentialResolver) DecryptConfig(cred db.AuthCredential) (CredentialConfig, error) {
	if strings.TrimSpace(cred.ConfigEncrypted) == "" {
		return CredentialConfig{}, nil
	}
	plain, err := r.crypto.Decrypt(cred.ConfigEncrypted)
	if err != nil {
		return CredentialConfig{}, err
	}
	if strings.TrimSpace(plain) == "" {
		return CredentialConfig{}, nil
	}
	var cfg CredentialConfig
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return CredentialConfig{}, err
	}
	return cfg, nil
}

func (r *CredentialResolver) ResolveHeaders(ctx context.Context, cred db.AuthCredential, signingCtx *SigningRequestContext) (map[string]string, error) {
	headers := make(map[string]string)
	if cred.AuthType == "" || cred.AuthType == "NONE" {
		return headers, nil
	}
	cfg, err := r.DecryptConfig(cred)
	if err != nil {
		return nil, err
	}

	switch cred.AuthType {
	case "NONE":
	case "API_KEY":
		headerName := strings.TrimSpace(cfg.HeaderName)
		if headerName == "" {
			headerName = defaultAPIKeyHeader
		}
		if strings.TrimSpace(cfg.APIKey) == "" {
			return nil, fmt.Errorf("API_KEY credential '%s' has empty apiKey", cred.Name)
		}
		headers[headerName] = cfg.APIKey
	case "BEARER_TOKEN":
		if strings.TrimSpace(cfg.Token) == "" {
			return nil, fmt.Errorf("BEARER_TOKEN credential '%s' has empty token", cred.Name)
		}
		headers["Authorization"] = "Bearer " + strings.TrimSpace(cfg.Token)
	case "BASIC_AUTH":
		encoded := base64.StdEncoding.EncodeToString([]byte(cfg.Username + ":" + cfg.Password))
		headers["Authorization"] = "Basic " + encoded
	case "HMAC_SHA256":
		if strings.TrimSpace(cfg.Secret) == "" {
			return nil, fmt.Errorf("HMAC_SHA256 credential '%s' has empty secret", cred.Name)
		}
		signed, err := SignHeaders(cfg.Secret, time.Now().Unix(), signingCtx)
		if err != nil {
			return nil, err
		}
		for k, v := range signed {
			headers[k] = v
		}
	case "OAUTH2_CLIENT_CREDENTIALS":
		cacheKey := cred.ID
		if cacheKey == "" {
			cacheKey = cred.Name
		}
		token, err := r.oauth2.GetAccessToken(ctx, cacheKey, cfg)
		if err != nil {
			return nil, err
		}
		headers["Authorization"] = "Bearer " + token
	case "SSH_PRIVATE_KEY", "SSH_PASSWORD":
		// Consumed directly by SSH executor.
	default:
		return nil, errors.New("unsupported auth type: " + cred.AuthType)
	}
	return headers, nil
}

func (r *CredentialResolver) BuildMaskedSummary(cred db.AuthCredential) string {
	cfg, err := r.DecryptConfig(cred)
	if err != nil {
		return "(decrypt error)"
	}
	switch cred.AuthType {
	case "NONE":
		return "No Auth"
	case "API_KEY":
		header := strings.TrimSpace(cfg.HeaderName)
		if header == "" {
			header = defaultAPIKeyHeader
		}
		return header + ": " + MaskSecret(cfg.APIKey)
	case "BEARER_TOKEN":
		return "Bearer " + MaskSecret(cfg.Token)
	case "BASIC_AUTH":
		return cfg.Username + " / " + MaskSecret(cfg.Password)
	case "HMAC_SHA256":
		return "HMAC Secret: " + MaskSecret(cfg.Secret)
	case "OAUTH2_CLIENT_CREDENTIALS":
		client := cfg.ClientID
		if client == "" {
			client = "-"
		}
		if u, err := url.Parse(strings.TrimSpace(cfg.TokenURL)); err == nil && u.Host != "" {
			return client + " @ " + u.Host
		}
		return "Client: " + client
	case "SSH_PRIVATE_KEY":
		user := cfg.Username
		if user == "" {
			user = "-"
		}
		if strings.TrimSpace(cfg.HostKeyFingerprint) != "" {
			return user + " · SSH Key (pinned)"
		}
		return user + " · SSH Key"
	case "SSH_PASSWORD":
		user := cfg.Username
		if user == "" {
			user = "-"
		}
		return user + " / " + MaskSecret(cfg.Password)
	default:
		return "-"
	}
}

// MaskSecret masks sensitive strings matching Java CredentialResolver.maskSecret.
func MaskSecret(secret string) string {
	if strings.TrimSpace(secret) == "" {
		return "(empty)"
	}
	if len(secret) <= 6 {
		return "******"
	}
	return secret[:3] + "••••" + secret[len(secret)-3:]
}
