package pdftools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"
)

const (
	SettingsSourceDatabase = "database"
	SettingsSourceEnv      = "env"
	SettingsSourceNone     = "none"

	maxProviderBaseURLLength = 2048
	maxProviderModelLength   = 200
	maxProviderAPIKeyLength  = 4096
)

// ValidationError is a client-correctable settings validation problem. The
// handler maps it to 422 VALIDATION_ERROR with details[0].field.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// SettingsMetadata is the masked view of the effective provider settings
// returned to admins. It never contains the API key or its ciphertext.
type SettingsMetadata struct {
	BaseURL    string
	ModelName  string
	APIKeySet  bool
	Configured bool
	Source     string // "database", "env", or "none"
	UpdatedAt  *time.Time
}

// SettingsUpdate is the admin input for PUT /v1/admin/pdf-tools/settings.
type SettingsUpdate struct {
	BaseURL   string
	ModelName string
	APIKey    string
}

// SettingsService resolves effective vision provider settings (database
// settings override environment fallback) and manages encrypted persistence.
type SettingsService struct {
	repo          pdfjobs.SettingsRepository
	sessionSecret []byte
	env           pdfjobs.ProviderConfig
	httpClient    *http.Client
	// providerTestTimeout is overridable in package tests; zero uses
	// ProviderTestTimeout (20s).
	providerTestTimeout time.Duration
}

func NewSettingsService(repo pdfjobs.SettingsRepository, sessionSecret []byte, env pdfjobs.ProviderConfig) *SettingsService {
	return &SettingsService{
		repo:          repo,
		sessionSecret: append([]byte(nil), sessionSecret...),
		env: pdfjobs.ProviderConfig{
			BaseURL:   strings.TrimSpace(env.BaseURL),
			ModelName: strings.TrimSpace(env.ModelName),
			APIKey:    strings.TrimSpace(env.APIKey),
		},
	}
}

// SetHTTPClient injects the HTTP client used by TestConnection (tests use a
// local TLS test server client). Redirects are always disabled by the tester.
// Production leaves this nil so net/http default transport verifies TLS.
func (s *SettingsService) SetHTTPClient(client *http.Client) {
	s.httpClient = client
}

// TestConnection resolves effective provider settings with optional per-request
// overrides, then performs one minimal OpenAI-compatible connectivity check.
// Nothing is persisted. Validation problems (invalid override or missing
// effective base_url/model_name/api_key) are returned as *ValidationError.
func (s *SettingsService) TestConnection(ctx context.Context, input SettingsTestInput) (SettingsTestResult, error) {
	baseOverride := ""
	if strings.TrimSpace(input.BaseURL) != "" {
		validated, err := validateProviderBaseURL(input.BaseURL)
		if err != nil {
			return SettingsTestResult{}, &ValidationError{Field: "base_url", Message: err.Error()}
		}
		baseOverride = validated
	}
	modelOverride := ""
	if strings.TrimSpace(input.ModelName) != "" {
		validated, err := validateProviderModelName(input.ModelName)
		if err != nil {
			return SettingsTestResult{}, &ValidationError{Field: "model_name", Message: err.Error()}
		}
		modelOverride = validated
	}
	keyOverride, err := normalizeProviderAPIKey(input.APIKey)
	if err != nil {
		return SettingsTestResult{}, &ValidationError{Field: "api_key", Message: err.Error()}
	}

	var stored *entity.PDFToolSettings
	if s.repo != nil {
		row, getErr := s.repo.GetSettings(ctx)
		if getErr == nil {
			stored = &row
		} else if !errors.Is(getErr, pdfjobs.ErrSettingsNotFound) {
			return SettingsTestResult{}, getErr
		}
	}

	// Effective base/model: DB overrides env; empty overrides use effective values.
	effectiveBase, effectiveModel := s.env.BaseURL, s.env.ModelName
	if stored != nil {
		effectiveBase, effectiveModel = stored.BaseURL, stored.ModelName
	}
	if baseOverride != "" {
		effectiveBase = baseOverride
	}
	baseURL, err := validateProviderBaseURL(effectiveBase)
	if err != nil {
		return SettingsTestResult{}, &ValidationError{Field: "base_url", Message: err.Error()}
	}
	if modelOverride != "" {
		effectiveModel = modelOverride
	}
	modelName, err := validateProviderModelName(effectiveModel)
	if err != nil {
		return SettingsTestResult{}, &ValidationError{Field: "model_name", Message: err.Error()}
	}

	// Effective key: override, else decrypted stored DB key, else env key. A
	// stored row with an unreadable key never silently falls back to env.
	apiKey := keyOverride
	if apiKey == "" {
		switch {
		case stored != nil:
			decrypted, decryptErr := pdfjobs.DecryptProviderKey(s.sessionSecret, stored.APIKeyCiphertext)
			if decryptErr != nil || strings.TrimSpace(decrypted) == "" {
				return SettingsTestResult{}, &ValidationError{Field: "api_key", Message: "API key tersimpan tidak dapat didekripsi dengan SESSION_SECRET saat ini; masukkan API key baru untuk uji koneksi"}
			}
			apiKey = strings.TrimSpace(decrypted)
		default:
			apiKey = strings.TrimSpace(s.env.APIKey)
			if apiKey == "" {
				return SettingsTestResult{}, &ValidationError{Field: "api_key", Message: "API key wajib diisi untuk uji koneksi"}
			}
		}
	}

	tester := ProviderTester{Client: s.httpClient, Timeout: s.providerTestTimeout}
	return tester.Check(ctx, baseURL, modelName, apiKey), nil
}

// Metadata returns the masked effective configuration. An undecryptable saved
// key is reported as configured=false/api_key_set=false instead of an error, so
// admins can still open the settings page and re-save the key.
func (s *SettingsService) Metadata(ctx context.Context) (SettingsMetadata, error) {
	_, meta, err := s.resolve(ctx)
	if err != nil {
		if errors.Is(err, pdfjobs.ErrProviderNotConfigured) || errors.Is(err, pdfjobs.ErrProviderKeyUnreadable) {
			return meta, nil
		}
		return SettingsMetadata{}, err
	}
	return meta, nil
}

// EffectiveProvider resolves the provider configuration for one job. Database
// settings override environment fallback. When a saved row exists, environment
// credentials are never mixed in; a stored key that cannot be decrypted yields
// ErrProviderKeyUnreadable instead of silently falling back.
func (s *SettingsService) EffectiveProvider(ctx context.Context) (pdfjobs.ProviderConfig, error) {
	provider, _, err := s.resolve(ctx)
	return provider, err
}

func (s *SettingsService) resolve(ctx context.Context) (pdfjobs.ProviderConfig, SettingsMetadata, error) {
	if s.repo != nil {
		row, err := s.repo.GetSettings(ctx)
		if err == nil {
			return s.resolveStored(row)
		}
		if !errors.Is(err, pdfjobs.ErrSettingsNotFound) {
			return pdfjobs.ProviderConfig{}, SettingsMetadata{}, err
		}
	}
	meta := s.envMetadata()
	if !meta.Configured {
		return pdfjobs.ProviderConfig{}, meta, pdfjobs.ErrProviderNotConfigured
	}
	return s.env, meta, nil
}

func (s *SettingsService) resolveStored(row entity.PDFToolSettings) (pdfjobs.ProviderConfig, SettingsMetadata, error) {
	updatedAt := row.UpdatedAt
	meta := SettingsMetadata{
		BaseURL:   row.BaseURL,
		ModelName: row.ModelName,
		Source:    SettingsSourceDatabase,
		UpdatedAt: &updatedAt,
	}
	key, decryptErr := pdfjobs.DecryptProviderKey(s.sessionSecret, row.APIKeyCiphertext)
	if decryptErr != nil {
		return pdfjobs.ProviderConfig{}, meta, fmt.Errorf("%w: %w", pdfjobs.ErrProviderKeyUnreadable, decryptErr)
	}
	provider := pdfjobs.ProviderConfig{BaseURL: row.BaseURL, ModelName: row.ModelName, APIKey: key}
	meta.APIKeySet = strings.TrimSpace(key) != ""
	meta.Configured = provider.Complete()
	if !meta.Configured {
		return pdfjobs.ProviderConfig{}, meta, pdfjobs.ErrProviderNotConfigured
	}
	return provider, meta, nil
}

func (s *SettingsService) envMetadata() SettingsMetadata {
	source := SettingsSourceNone
	if s.env.BaseURL != "" || s.env.ModelName != "" || s.env.APIKey != "" {
		source = SettingsSourceEnv
	}
	return SettingsMetadata{
		BaseURL:    s.env.BaseURL,
		ModelName:  s.env.ModelName,
		APIKeySet:  s.env.APIKey != "",
		Configured: s.env.Complete(),
		Source:     source,
	}
}

// Update validates and persists the singleton settings. An omitted/empty API
// key keeps the existing encrypted key when present; on first save without a
// key it falls back to the environment API key, and only fails when neither
// exists.
func (s *SettingsService) Update(ctx context.Context, updatedBy int64, input SettingsUpdate) (SettingsMetadata, error) {
	baseURL, err := validateProviderBaseURL(input.BaseURL)
	if err != nil {
		return SettingsMetadata{}, &ValidationError{Field: "base_url", Message: err.Error()}
	}
	modelName, err := validateProviderModelName(input.ModelName)
	if err != nil {
		return SettingsMetadata{}, &ValidationError{Field: "model_name", Message: err.Error()}
	}
	apiKey, err := normalizeProviderAPIKey(input.APIKey)
	if err != nil {
		return SettingsMetadata{}, &ValidationError{Field: "api_key", Message: err.Error()}
	}

	existing, getErr := s.repo.GetSettings(ctx)
	hasExisting := getErr == nil
	if getErr != nil && !errors.Is(getErr, pdfjobs.ErrSettingsNotFound) {
		return SettingsMetadata{}, getErr
	}

	var ciphertext string
	switch {
	case apiKey != "":
		ciphertext, err = pdfjobs.EncryptProviderKey(s.sessionSecret, apiKey)
		if err != nil {
			return SettingsMetadata{}, fmt.Errorf("encrypt provider key: %w", err)
		}
	case hasExisting:
		_, existingMeta, _ := s.resolveStored(existing)
		if !existingMeta.APIKeySet {
			return SettingsMetadata{}, &ValidationError{Field: "api_key", Message: "API key tersimpan tidak dapat didekripsi dengan SESSION_SECRET saat ini; masukkan API key baru"}
		}
		ciphertext = existing.APIKeyCiphertext
	default:
		envKey := strings.TrimSpace(s.env.APIKey)
		if envKey == "" {
			return SettingsMetadata{}, &ValidationError{Field: "api_key", Message: "API key wajib diisi saat pertama kali menyimpan pengaturan"}
		}
		ciphertext, err = pdfjobs.EncryptProviderKey(s.sessionSecret, envKey)
		if err != nil {
			return SettingsMetadata{}, fmt.Errorf("encrypt provider key: %w", err)
		}
	}

	saved, err := s.repo.UpsertSettings(ctx, baseURL, modelName, ciphertext, &updatedBy)
	if err != nil {
		return SettingsMetadata{}, err
	}
	_, meta, resolveErr := s.resolveStored(saved)
	if resolveErr != nil {
		return SettingsMetadata{}, resolveErr
	}
	return meta, nil
}

func validateProviderBaseURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("Base URL wajib diisi")
	}
	if utf8.RuneCountInString(value) > maxProviderBaseURLLength {
		return "", fmt.Errorf("Base URL maksimal %d karakter", maxProviderBaseURLLength)
	}
	if hasControlChars(value) || strings.ContainsAny(value, " \t") {
		return "", errors.New("Base URL mengandung karakter yang tidak didukung")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "" {
		return "", errors.New("Base URL harus berupa URL HTTPS absolut tanpa kredensial, query, atau fragment")
	}
	normalized := strings.TrimRight(value, "/")
	if normalized == "https:" || normalized == "" {
		return "", errors.New("Base URL harus berupa URL HTTPS absolut tanpa kredensial, query, atau fragment")
	}
	return normalized, nil
}

func validateProviderModelName(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("Model wajib diisi")
	}
	if utf8.RuneCountInString(value) > maxProviderModelLength {
		return "", fmt.Errorf("Model maksimal %d karakter", maxProviderModelLength)
	}
	if hasControlChars(value) {
		return "", errors.New("Model mengandung karakter yang tidak didukung")
	}
	return value, nil
}

// normalizeProviderAPIKey trims the key and treats empty/whitespace as omitted.
func normalizeProviderAPIKey(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len(value) > maxProviderAPIKeyLength {
		return "", fmt.Errorf("API key maksimal %d karakter", maxProviderAPIKeyLength)
	}
	if hasControlChars(value) {
		return "", errors.New("API key mengandung karakter yang tidak didukung")
	}
	return value, nil
}

func hasControlChars(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
