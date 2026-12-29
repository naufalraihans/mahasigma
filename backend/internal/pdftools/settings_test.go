package pdftools

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"
)

type memSettingsRepo struct {
	mu            sync.Mutex
	row           *entity.PDFToolSettings
	getErr        error
	upsertErr     error
	upsertCalls   int
	lastUpdatedBy *int64
}

func (r *memSettingsRepo) GetSettings(ctx context.Context) (entity.PDFToolSettings, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFToolSettings{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.getErr != nil {
		return entity.PDFToolSettings{}, r.getErr
	}
	if r.row == nil {
		return entity.PDFToolSettings{}, pdfjobs.ErrSettingsNotFound
	}
	return *r.row, nil
}

func (r *memSettingsRepo) UpsertSettings(ctx context.Context, baseURL, modelName, apiKeyCiphertext string, updatedBy *int64) (entity.PDFToolSettings, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFToolSettings{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.upsertErr != nil {
		return entity.PDFToolSettings{}, r.upsertErr
	}
	r.upsertCalls++
	r.lastUpdatedBy = updatedBy
	saved := entity.PDFToolSettings{
		BaseURL: baseURL, ModelName: modelName, APIKeyCiphertext: apiKeyCiphertext,
		UpdatedBy: updatedBy, UpdatedAt: time.Now(),
	}
	r.row = &saved
	return saved, nil
}

func (r *memSettingsRepo) snapshot() *entity.PDFToolSettings {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.row == nil {
		return nil
	}
	copied := *r.row
	return &copied
}

var testSessionSecret = []byte("0123456789abcdef0123456789abcdef")

func TestSettingsEnvFallback(t *testing.T) {
	ctx := context.Background()
	repo := &memSettingsRepo{}

	t.Run("no env and no row is unconfigured", func(t *testing.T) {
		service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})
		meta, err := service.Metadata(ctx)
		if err != nil {
			t.Fatalf("Metadata() error = %v", err)
		}
		if meta.Source != SettingsSourceNone || meta.Configured || meta.APIKeySet || meta.BaseURL != "" || meta.ModelName != "" || meta.UpdatedAt != nil {
			t.Fatalf("metadata = %+v", meta)
		}
		if _, err := service.EffectiveProvider(ctx); !errors.Is(err, pdfjobs.ErrProviderNotConfigured) {
			t.Fatalf("EffectiveProvider() error = %v, want ErrProviderNotConfigured", err)
		}
	})

	t.Run("partial env is reported as env source but unconfigured", func(t *testing.T) {
		service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{
			BaseURL: "https://env.example.test/v1", ModelName: "env-model",
		})
		meta, err := service.Metadata(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if meta.Source != SettingsSourceEnv || meta.Configured || meta.APIKeySet || meta.BaseURL != "https://env.example.test/v1" || meta.ModelName != "env-model" || meta.UpdatedAt != nil {
			t.Fatalf("metadata = %+v", meta)
		}
		if _, err := service.EffectiveProvider(ctx); !errors.Is(err, pdfjobs.ErrProviderNotConfigured) {
			t.Fatalf("EffectiveProvider() error = %v, want ErrProviderNotConfigured", err)
		}
	})

	t.Run("complete env fallback is effective provider", func(t *testing.T) {
		env := pdfjobs.ProviderConfig{BaseURL: " https://env.example.test/v1 ", ModelName: " env-model ", APIKey: " env-key "}
		service := NewSettingsService(repo, testSessionSecret, env)
		meta, err := service.Metadata(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if meta.Source != SettingsSourceEnv || !meta.Configured || !meta.APIKeySet || meta.BaseURL != "https://env.example.test/v1" || meta.ModelName != "env-model" || meta.UpdatedAt != nil {
			t.Fatalf("metadata = %+v", meta)
		}
		provider, err := service.EffectiveProvider(ctx)
		if err != nil {
			t.Fatalf("EffectiveProvider() error = %v", err)
		}
		if provider.BaseURL != "https://env.example.test/v1" || provider.ModelName != "env-model" || provider.APIKey != "env-key" {
			t.Fatalf("provider = %+v", provider)
		}
	})
}

func TestSettingsUpdateEncryptsAndDbOverridesEnv(t *testing.T) {
	ctx := context.Background()
	repo := &memSettingsRepo{}
	env := pdfjobs.ProviderConfig{BaseURL: "https://env.example.test/v1", ModelName: "env-model", APIKey: "env-key"}
	service := NewSettingsService(repo, testSessionSecret, env)

	const key = "db-plain-api-key-123"
	meta, err := service.Update(ctx, 42, SettingsUpdate{
		BaseURL: " https://vision.example.test/v1/ ", ModelName: " provider/model ", APIKey: " " + key + " ",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if meta.BaseURL != "https://vision.example.test/v1" || meta.ModelName != "provider/model" {
		t.Errorf("normalized metadata = %+v", meta)
	}
	if !meta.Configured || !meta.APIKeySet || meta.Source != SettingsSourceDatabase || meta.UpdatedAt == nil {
		t.Errorf("metadata flags = %+v", meta)
	}
	stored := repo.snapshot()
	if stored == nil {
		t.Fatal("settings not saved")
	}
	if stored.APIKeyCiphertext == "" || stored.APIKeyCiphertext == key || strings.Contains(stored.APIKeyCiphertext, key) {
		t.Fatalf("API key stored unencrypted: %q", stored.APIKeyCiphertext)
	}
	if repo.lastUpdatedBy == nil || *repo.lastUpdatedBy != 42 || stored.UpdatedBy == nil || *stored.UpdatedBy != 42 {
		t.Errorf("updated_by = %v / %v, want 42", repo.lastUpdatedBy, stored.UpdatedBy)
	}
	if decrypted, err := pdfjobs.DecryptProviderKey(testSessionSecret, stored.APIKeyCiphertext); err != nil || decrypted != key {
		t.Fatalf("ciphertext roundtrip = %q, %v", decrypted, err)
	}

	// DB settings override env wholesale, even though env is complete.
	provider, err := service.EffectiveProvider(ctx)
	if err != nil {
		t.Fatalf("EffectiveProvider() error = %v", err)
	}
	if provider.BaseURL != "https://vision.example.test/v1" || provider.ModelName != "provider/model" || provider.APIKey != key {
		t.Fatalf("effective provider = %+v, want database settings", provider)
	}
	readMeta, err := service.Metadata(ctx)
	if err != nil || readMeta.Source != SettingsSourceDatabase || !readMeta.Configured || !readMeta.APIKeySet {
		t.Fatalf("Metadata() = %+v, %v", readMeta, err)
	}
}

func TestSettingsUpdateKeepsExistingKeyWhenOmitted(t *testing.T) {
	ctx := context.Background()
	repo := &memSettingsRepo{}
	service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})

	if _, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: "https://one.example.test/v1", ModelName: "model-1", APIKey: "first-key"}); err != nil {
		t.Fatal(err)
	}
	firstCiphertext := repo.snapshot().APIKeyCiphertext

	for name, apiKey := range map[string]string{"omitted": "", "spaces": "   \t"} {
		t.Run(name, func(t *testing.T) {
			meta, err := service.Update(ctx, 2, SettingsUpdate{BaseURL: "https://two.example.test/v1", ModelName: "model-2", APIKey: apiKey})
			if err != nil {
				t.Fatalf("Update() error = %v", err)
			}
			if meta.BaseURL != "https://two.example.test/v1" || meta.ModelName != "model-2" || !meta.Configured || !meta.APIKeySet {
				t.Errorf("metadata = %+v", meta)
			}
			snapshot := repo.snapshot()
			if snapshot.APIKeyCiphertext != firstCiphertext {
				t.Fatal("existing ciphertext was re-encrypted or changed when api_key omitted")
			}
			if snapshot.UpdatedBy == nil || *snapshot.UpdatedBy != 2 {
				t.Errorf("updated_by = %v, want 2", snapshot.UpdatedBy)
			}
			provider, err := service.EffectiveProvider(ctx)
			if err != nil || provider.APIKey != "first-key" || provider.BaseURL != "https://two.example.test/v1" || provider.ModelName != "model-2" {
				t.Fatalf("EffectiveProvider() = %+v, %v", provider, err)
			}
		})
	}
}

func TestSettingsUpdateFirstSaveKeyRules(t *testing.T) {
	ctx := context.Background()

	t.Run("first save without key and no env key is rejected", func(t *testing.T) {
		repo := &memSettingsRepo{}
		service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})
		_, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model"})
		var validationErr *ValidationError
		if !errors.As(err, &validationErr) || validationErr.Field != "api_key" {
			t.Fatalf("error = %v, want ValidationError field api_key", err)
		}
		if repo.snapshot() != nil || repo.upsertCalls != 0 {
			t.Fatal("rejected first save wrote a settings row")
		}
	})

	t.Run("first save without key falls back to env key", func(t *testing.T) {
		repo := &memSettingsRepo{}
		service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{
			BaseURL: "https://env.example.test/v1", ModelName: "env-model", APIKey: "env-fallback-key",
		})
		meta, err := service.Update(ctx, 7, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "db-model"})
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if meta.Source != SettingsSourceDatabase || !meta.Configured || !meta.APIKeySet || meta.BaseURL != "https://vision.example.test/v1" || meta.ModelName != "db-model" {
			t.Fatalf("metadata = %+v", meta)
		}
		stored := repo.snapshot()
		if strings.Contains(stored.APIKeyCiphertext, "env-fallback-key") {
			t.Fatal("env fallback key stored in plaintext")
		}
		if decrypted, err := pdfjobs.DecryptProviderKey(testSessionSecret, stored.APIKeyCiphertext); err != nil || decrypted != "env-fallback-key" {
			t.Fatalf("stored env fallback key roundtrip = %q, %v", decrypted, err)
		}
		provider, err := service.EffectiveProvider(ctx)
		if err != nil || provider.BaseURL != "https://vision.example.test/v1" || provider.ModelName != "db-model" || provider.APIKey != "env-fallback-key" {
			t.Fatalf("effective provider = %+v, %v", provider, err)
		}
	})
}

func TestSettingsUpdateValidation(t *testing.T) {
	ctx := context.Background()
	repo := &memSettingsRepo{}
	service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})
	base := SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model", APIKey: "key"}

	cases := []struct {
		name   string
		mutate func(*SettingsUpdate)
		field  string
	}{
		{name: "empty base url", mutate: func(u *SettingsUpdate) { u.BaseURL = "  " }, field: "base_url"},
		{name: "http base url", mutate: func(u *SettingsUpdate) { u.BaseURL = "http://vision.example.test/v1" }, field: "base_url"},
		{name: "relative base url", mutate: func(u *SettingsUpdate) { u.BaseURL = "/v1" }, field: "base_url"},
		{name: "base url credentials", mutate: func(u *SettingsUpdate) { u.BaseURL = "https://user:pass@vision.example.test/v1" }, field: "base_url"},
		{name: "base url query", mutate: func(u *SettingsUpdate) { u.BaseURL = "https://vision.example.test/v1?a=b" }, field: "base_url"},
		{name: "base url fragment", mutate: func(u *SettingsUpdate) { u.BaseURL = "https://vision.example.test/v1#frag" }, field: "base_url"},
		{name: "base url space", mutate: func(u *SettingsUpdate) { u.BaseURL = "https://vision.example.test/v 1" }, field: "base_url"},
		{name: "base url too long", mutate: func(u *SettingsUpdate) { u.BaseURL = "https://vision.example.test/" + strings.Repeat("a", 2050) }, field: "base_url"},
		{name: "base url control", mutate: func(u *SettingsUpdate) { u.BaseURL = "https://vision.example.test/v\n1" }, field: "base_url"},
		{name: "empty model", mutate: func(u *SettingsUpdate) { u.ModelName = " \t " }, field: "model_name"},
		{name: "model too long", mutate: func(u *SettingsUpdate) { u.ModelName = strings.Repeat("m", 201) }, field: "model_name"},
		{name: "model control", mutate: func(u *SettingsUpdate) { u.ModelName = "bad\x00model" }, field: "model_name"},
		{name: "api key control", mutate: func(u *SettingsUpdate) { u.APIKey = "key\nwith-newline" }, field: "api_key"},
		{name: "api key too long", mutate: func(u *SettingsUpdate) { u.APIKey = strings.Repeat("k", 4097) }, field: "api_key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := base
			tc.mutate(&input)
			_, err := service.Update(ctx, 1, input)
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("Update() error = %v, want ValidationError", err)
			}
			if validationErr.Field != tc.field {
				t.Fatalf("field = %q, want %q (%s)", validationErr.Field, tc.field, validationErr.Message)
			}
		})
	}
	if repo.snapshot() != nil || repo.upsertCalls != 0 {
		t.Fatal("invalid settings were persisted")
	}

	// Boundary lengths are accepted after trimming/normalization.
	if _, err := service.Update(ctx, 1, SettingsUpdate{
		BaseURL:   "https://vision.example.test/" + strings.Repeat("a", 2020), // exactly 2048 chars
		ModelName: strings.Repeat("m", 200),
		APIKey:    strings.Repeat("k", 4096),
	}); err != nil {
		t.Fatalf("boundary-length settings rejected: %v", err)
	}
}

func TestSettingsUndecryptableRowWithChangedSessionSecret(t *testing.T) {
	ctx := context.Background()
	repo := &memSettingsRepo{}
	original := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})
	if _, err := original.Update(ctx, 1, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model", APIKey: "original-key"}); err != nil {
		t.Fatal(err)
	}
	originalCiphertext := repo.snapshot().APIKeyCiphertext

	newSecret := []byte("a-different-session-secret-after-rotation")
	rotated := NewSettingsService(repo, newSecret, pdfjobs.ProviderConfig{
		BaseURL: "https://env.example.test/v1", ModelName: "env-model", APIKey: "env-key",
	})

	meta, err := rotated.Metadata(ctx)
	if err != nil {
		t.Fatalf("Metadata() with unreadable key error = %v, want nil with configured=false", err)
	}
	if meta.Source != SettingsSourceDatabase || meta.Configured || meta.APIKeySet || meta.BaseURL != "https://vision.example.test/v1" || meta.ModelName != "model" || meta.UpdatedAt == nil {
		t.Fatalf("metadata = %+v", meta)
	}
	if _, err := rotated.EffectiveProvider(ctx); !errors.Is(err, pdfjobs.ErrProviderKeyUnreadable) {
		t.Fatalf("EffectiveProvider() error = %v, want ErrProviderKeyUnreadable", err)
	}

	// Omitting the key cannot preserve an unreadable ciphertext.
	_, err = rotated.Update(ctx, 2, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model"})
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) || validationErr.Field != "api_key" {
		t.Fatalf("Update() without key on unreadable row error = %v, want ValidationError api_key", err)
	}
	if repo.snapshot().APIKeyCiphertext != originalCiphertext {
		t.Fatal("rejected update changed ciphertext")
	}

	// Re-entering the key repairs the row under the current session secret.
	if _, err := rotated.Update(ctx, 3, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model", APIKey: "new-key"}); err != nil {
		t.Fatalf("repair Update() error = %v", err)
	}
	provider, err := rotated.EffectiveProvider(ctx)
	if err != nil || provider.APIKey != "new-key" {
		t.Fatalf("EffectiveProvider() after repair = %+v, %v", provider, err)
	}
	if _, err := original.EffectiveProvider(ctx); !errors.Is(err, pdfjobs.ErrProviderKeyUnreadable) {
		t.Fatalf("old secret EffectiveProvider() error = %v, want ErrProviderKeyUnreadable", err)
	}
	oldMeta, err := original.Metadata(ctx)
	if err != nil || oldMeta.Configured || oldMeta.APIKeySet || oldMeta.Source != SettingsSourceDatabase {
		t.Fatalf("old secret Metadata() = %+v, %v", oldMeta, err)
	}
}

func TestSettingsRepositoryErrorsPropagate(t *testing.T) {
	ctx := context.Background()
	repoErr := errors.New("settings db down")
	repo := &memSettingsRepo{getErr: repoErr}
	service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{
		BaseURL: "https://env.example.test/v1", ModelName: "env-model", APIKey: "env-key",
	})
	if _, err := service.Metadata(ctx); !errors.Is(err, repoErr) {
		t.Errorf("Metadata() error = %v, want repository error", err)
	}
	if _, err := service.EffectiveProvider(ctx); !errors.Is(err, repoErr) {
		t.Errorf("EffectiveProvider() error = %v, want repository error", err)
	}
	if _, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model", APIKey: "key"}); !errors.Is(err, repoErr) {
		t.Errorf("Update() error = %v, want repository error", err)
	}

	repo = &memSettingsRepo{upsertErr: repoErr}
	service = NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})
	if _, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: "https://vision.example.test/v1", ModelName: "model", APIKey: "key"}); !errors.Is(err, repoErr) {
		t.Errorf("Update() upsert error = %v, want repository error", err)
	}
}

func TestSettingsEffectiveProviderIsDynamicPerCall(t *testing.T) {
	ctx := context.Background()
	repo := &memSettingsRepo{}
	service := NewSettingsService(repo, testSessionSecret, pdfjobs.ProviderConfig{})

	if _, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: "https://one.example.test/v1", ModelName: "model-1", APIKey: "key-1"}); err != nil {
		t.Fatal(err)
	}
	first, err := service.EffectiveProvider(ctx)
	if err != nil || first.BaseURL != "https://one.example.test/v1" || first.ModelName != "model-1" || first.APIKey != "key-1" {
		t.Fatalf("first EffectiveProvider() = %+v, %v", first, err)
	}
	if _, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: "https://two.example.test/v1", ModelName: "model-2", APIKey: "key-2"}); err != nil {
		t.Fatal(err)
	}
	second, err := service.EffectiveProvider(ctx)
	if err != nil || second.BaseURL != "https://two.example.test/v1" || second.ModelName != "model-2" || second.APIKey != "key-2" {
		t.Fatalf("second EffectiveProvider() = %+v, %v", second, err)
	}
}
