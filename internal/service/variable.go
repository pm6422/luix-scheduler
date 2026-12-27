package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/id"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/model"
)

const secretMaskValue = "••••••••"

var variableNameRegexp = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

type VariableView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	IsSecret    bool      `json:"isSecret"`
	Value       string    `json:"value"`
	MaskedValue string    `json:"maskedValue"`
	Description *string   `json:"description"`
	UsageCount  int64     `json:"usageCount"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type VariableForm struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name"`
	IsSecret       bool   `json:"isSecret"`
	Value          string `json:"value,omitempty"`
	Description    string `json:"description,omitempty"`
	HasStoredValue bool   `json:"hasStoredValue"`
}

type VariableService struct {
	queries *db.Queries
	crypto  *crypto.AesGcmCrypto
}

func NewVariableService(queries *db.Queries, aesCrypto *crypto.AesGcmCrypto) *VariableService {
	return &VariableService{queries: queries, crypto: aesCrypto}
}

func (s *VariableService) ListAllViews(ctx context.Context) ([]VariableView, error) {
	rows, err := s.queries.ListVariablesOrderByName(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]VariableView, 0, len(rows))
	for _, row := range rows {
		view, err := s.toView(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *VariableService) GetByID(ctx context.Context, varID string) (db.AppVariable, error) {
	row, err := s.queries.GetVariableByID(ctx, varID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.AppVariable{}, web.Invalid("Variable not found: %s", varID)
	}
	return row, err
}

func (s *VariableService) ToEditForm(ctx context.Context, varID string) (VariableForm, error) {
	row, err := s.GetByID(ctx, varID)
	if err != nil {
		return VariableForm{}, err
	}
	val := ""
	if !row.IsSecret {
		plain, err := s.crypto.Decrypt(row.ValueEncrypted)
		if err != nil {
			return VariableForm{}, err
		}
		val = plain
	}
	return VariableForm{
		ID:             row.ID,
		Name:           row.Name,
		IsSecret:       row.IsSecret,
		Value:          val,
		Description:    model.PgTextString(row.Description),
		HasStoredValue: true,
	}, nil
}

func (s *VariableService) Create(ctx context.Context, form VariableForm) (VariableView, error) {
	name, err := s.validateName(ctx, form.Name, "")
	if err != nil {
		return VariableView{}, err
	}
	if form.Value == "" {
		return VariableView{}, web.Invalid("Variable value is required")
	}
	if strings.ContainsRune(form.Value, '\x00') {
		return VariableView{}, web.Invalid("Variable value must not contain NUL bytes")
	}
	enc, err := s.crypto.Encrypt(form.Value)
	if err != nil {
		return VariableView{}, err
	}
	now := time.Now().UTC()
	saved, err := s.queries.UpsertVariable(ctx, db.UpsertVariableParams{
		ID:             id.NextIDString(),
		Name:           name,
		IsSecret:       form.IsSecret,
		ValueEncrypted: enc,
		Description:    model.PgText(strings.TrimSpace(form.Description)),
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		return VariableView{}, err
	}
	return s.toView(ctx, saved)
}

func (s *VariableService) Update(ctx context.Context, varID string, form VariableForm) (VariableView, error) {
	existing, err := s.GetByID(ctx, varID)
	if err != nil {
		return VariableView{}, err
	}
	name, err := s.validateName(ctx, form.Name, varID)
	if err != nil {
		return VariableView{}, err
	}
	if name != existing.Name {
		httpUsage, err := s.queries.CountHTTPJobsByVariableID(ctx, varID)
		if err != nil {
			return VariableView{}, err
		}
		if httpUsage > 0 {
			return VariableView{}, web.Conflict("Cannot rename variable while referenced by %d HTTP job(s) via {{%s}}", httpUsage, existing.Name)
		}
	}
	if existing.IsSecret && !form.IsSecret && form.Value == "" {
		return VariableView{}, web.Invalid("Changing a secret to a plain variable requires entering a new value")
	}
	enc := existing.ValueEncrypted
	if form.Value != "" {
		if strings.ContainsRune(form.Value, '\x00') {
			return VariableView{}, web.Invalid("Variable value must not contain NUL bytes")
		}
		enc, err = s.crypto.Encrypt(form.Value)
		if err != nil {
			return VariableView{}, err
		}
	}
	saved, err := s.queries.UpsertVariable(ctx, db.UpsertVariableParams{
		ID:             existing.ID,
		Name:           name,
		IsSecret:       form.IsSecret,
		ValueEncrypted: enc,
		Description:    model.PgText(strings.TrimSpace(form.Description)),
		CreatedAt:      existing.CreatedAt,
		UpdatedAt:      time.Now().UTC(),
	})
	if err != nil {
		return VariableView{}, err
	}
	return s.toView(ctx, saved)
}

func (s *VariableService) Delete(ctx context.Context, varID string) error {
	usage, err := s.queries.CountJobsByVariableID(ctx, varID)
	if err != nil {
		return err
	}
	if usage > 0 {
		return web.Conflict("Variable is still referenced by %d job(s)", usage)
	}
	return s.queries.DeleteVariableByID(ctx, varID)
}

func (s *VariableService) validateName(ctx context.Context, rawName, excludeID string) (string, error) {
	name := strings.ToUpper(strings.TrimSpace(rawName))
	if name == "" {
		return "", web.Invalid("Variable name is required")
	}
	if len(name) > 100 {
		return "", web.Invalid("Variable name must be at most 100 characters")
	}
	if !variableNameRegexp.MatchString(name) {
		return "", web.Invalid("Variable name must start with A-Z or _ and contain only A-Z, 0-9, and _")
	}
	var dup bool
	var err error
	if excludeID == "" {
		dup, err = s.queries.VariableExistsByName(ctx, name)
	} else {
		dup, err = s.queries.VariableExistsByNameAndIDNot(ctx, db.VariableExistsByNameAndIDNotParams{
			Name: name,
			ID:   excludeID,
		})
	}
	if err != nil {
		return "", err
	}
	if dup {
		return "", web.Invalid("Variable name '%s' already exists", name)
	}
	return name, nil
}

func (s *VariableService) toView(ctx context.Context, row db.AppVariable) (VariableView, error) {
	usage, _ := s.queries.CountJobsByVariableID(ctx, row.ID)
	val := ""
	masked := secretMaskValue
	if !row.IsSecret {
		plain, err := s.crypto.Decrypt(row.ValueEncrypted)
		if err != nil {
			masked = "(decrypt error)"
		} else {
			val = plain
			runes := []rune(plain)
			if len(runes) > 80 {
				masked = string(runes[:80]) + "…"
			} else {
				masked = plain
			}
		}
	}
	return VariableView{
		ID:          row.ID,
		Name:        row.Name,
		IsSecret:    row.IsSecret,
		Value:       val,
		MaskedValue: masked,
		Description: model.PgTextPtr(row.Description),
		UsageCount:  usage,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}
