package executor

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-scheduler/internal/db"
)

var (
	templateVarRegexp        = regexp.MustCompile(`\{\{([A-Z_][A-Z0-9_]*)\}\}`)
	leadingTemplateVarRegexp = regexp.MustCompile(`^\{\{[A-Z_][A-Z0-9_]*\}\}`)
)

// ExtractTemplateVarNames returns sorted unique variable names referenced via {{NAME}} across texts.
func ExtractTemplateVarNames(texts ...string) []string {
	seen := make(map[string]struct{})
	for _, text := range texts {
		if text == "" {
			continue
		}
		for _, m := range templateVarRegexp.FindAllStringSubmatch(text, -1) {
			if len(m) >= 2 {
				seen[m[1]] = struct{}{}
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ExtractHTTPTemplateVarNames returns sorted unique {{NAME}} references in URL, header values, and body.
func ExtractHTTPTemplateVarNames(target HTTPTargetConfig) []string {
	texts := make([]string, 0, 2+len(target.Headers))
	texts = append(texts, target.URL)
	for _, v := range target.Headers {
		texts = append(texts, v)
	}
	if target.Body != nil {
		texts = append(texts, *target.Body)
	}
	return ExtractTemplateVarNames(texts...)
}

// RenderTemplate substitutes every {{NAME}} placeholder with its value from values when present.
func RenderTemplate(text string, values map[string]string) string {
	if text == "" || len(values) == 0 || !strings.Contains(text, "{{") {
		return text
	}
	return templateVarRegexp.ReplaceAllStringFunc(text, func(match string) string {
		name := match[2 : len(match)-2]
		if val, ok := values[name]; ok {
			return val
		}
		return match
	})
}

// SanitizeTemplateURLForValidation replaces template placeholders so URL syntax validation
// accepts patterns like "https://{{API_HOST}}/sync", "{{API_BASE_URL}}/sync", or "?key={{KEY}}".
func SanitizeTemplateURLForValidation(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return trimmed
	}
	sanitized := leadingTemplateVarRegexp.ReplaceAllString(trimmed, "https://placeholder")
	return templateVarRegexp.ReplaceAllString(sanitized, "placeholder")
}

// ResolveHTTPTarget decrypts referenced app_variable rows and renders {{NAME}} placeholders
// into a cloned HTTPTargetConfig, returning secret values that must be redacted from logs and errors.
func ResolveHTTPTarget(
	ctx context.Context,
	queries *db.Queries,
	aesCrypto *crypto.AesGcmCrypto,
	target HTTPTargetConfig,
) (HTTPTargetConfig, []string, error) {
	names := ExtractHTTPTemplateVarNames(target)
	if len(names) == 0 {
		return target, nil, nil
	}
	if queries == nil || aesCrypto == nil {
		return HTTPTargetConfig{}, nil, errors.New("encryption key or database is not configured for resolving variables")
	}

	rows, err := queries.ListVariablesByNames(ctx, names)
	if err != nil {
		return HTTPTargetConfig{}, nil, err
	}
	byName := make(map[string]db.AppVariable, len(rows))
	for _, row := range rows {
		byName[row.Name] = row
	}

	values := make(map[string]string, len(names))
	var secrets []string
	for _, name := range names {
		row, ok := byName[name]
		if !ok {
			return HTTPTargetConfig{}, nil, fmt.Errorf("variable not found: %s", name)
		}
		plain, err := aesCrypto.Decrypt(row.ValueEncrypted)
		if err != nil {
			return HTTPTargetConfig{}, nil, fmt.Errorf("failed to decrypt variable '%s': %w", name, err)
		}
		values[name] = plain
		if row.IsSecret {
			secrets = append(secrets, plain)
		}
	}

	resolved := target
	resolved.URL = RenderTemplate(target.URL, values)
	if len(target.Headers) > 0 {
		clonedHeaders := make(map[string]string, len(target.Headers))
		for k, v := range target.Headers {
			clonedHeaders[k] = RenderTemplate(v, values)
		}
		resolved.Headers = clonedHeaders
	}
	if target.Body != nil {
		renderedBody := RenderTemplate(*target.Body, values)
		resolved.Body = &renderedBody
	}
	return resolved, secrets, nil
}
