package config

import (
	"strings"
	"testing"
)

func TestLoadUsesDefaults(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("APP_ENV", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, "development")
	}
	if cfg.HTTPAddr != "127.0.0.1:8080" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:8080")
	}
	if cfg.PoolConfig == nil || cfg.PoolConfig.ConnConfig.Database != "mahasigma" {
		t.Errorf("PoolConfig was not parsed for the configured database")
	}
	if len(cfg.SessionSecret) != 32 {
		t.Errorf("SessionSecret length = %d, want 32 bytes", len(cfg.SessionSecret))
	}
	if got := cfg.PoolConfig.ConnConfig.RuntimeParams["timezone"]; got != "Etc/GMT-7" {
		t.Errorf("PostgreSQL session timezone = %q, want fixed GMT+7", got)
	}
	if cfg.PublicBaseURL != "https://mahasigma.cloud" {
		t.Errorf("PublicBaseURL = %q, want default URL", cfg.PublicBaseURL)
	}
	if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != "http://localhost:5173" {
		t.Errorf("AllowedOrigins = %#v, want [http://localhost:5173]", cfg.AllowedOrigins)
	}
	if cfg.DokuClientID != "" || cfg.DokuSecretKey != "" || cfg.DokuIsProduction || cfg.OrderExpiryHours != 24 {
		t.Errorf("DOKU defaults = (%q, %q, %v, %d), want empty/false/24", cfg.DokuClientID, cfg.DokuSecretKey, cfg.DokuIsProduction, cfg.OrderExpiryHours)
	}
	if cfg.GoogleClientID != "" || cfg.GoogleClientSecret != "" || cfg.GoogleRedirectURL != "" || cfg.GoogleOAuthConfigured() {
		t.Errorf("Google OAuth defaults = (%q, %q, %q, %v), want empty/false", cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL, cfg.GoogleOAuthConfigured())
	}
}

func TestLoadGoogleOAuthConfiguration(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55435/mahasigma?sslmode=disable")

	t.Run("trimmed values configure Google OAuth", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", " google-client-id ")
		t.Setenv("GOOGLE_CLIENT_SECRET", "\tgoogle-client-secret\n")
		t.Setenv("GOOGLE_REDIRECT_URL", " http://localhost:8080/v1/auth/google/callback ")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.GoogleClientID != "google-client-id" || cfg.GoogleClientSecret != "google-client-secret" || cfg.GoogleRedirectURL != "http://localhost:8080/v1/auth/google/callback" {
			t.Fatal("Google OAuth values were not trimmed and loaded from env")
		}
		if !cfg.GoogleOAuthConfigured() {
			t.Fatal("GoogleOAuthConfigured() = false, want true")
		}
	})

	t.Run("whitespace-only values are treated as missing", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "  ")
		t.Setenv("GOOGLE_CLIENT_SECRET", "\t")
		t.Setenv("GOOGLE_REDIRECT_URL", " ")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.GoogleClientID != "" || cfg.GoogleClientSecret != "" || cfg.GoogleRedirectURL != "" || cfg.GoogleOAuthConfigured() {
			t.Fatal("whitespace-only Google OAuth values should be empty and unconfigured")
		}
	})

	t.Run("partial configuration loads as unconfigured", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "google-client-id")
		t.Setenv("GOOGLE_CLIENT_SECRET", "")
		t.Setenv("GOOGLE_REDIRECT_URL", "https://api.mahasigma.cloud/v1/auth/google/callback")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.GoogleOAuthConfigured() {
			t.Fatal("partial Google OAuth configuration must be treated as not configured")
		}
	})

	t.Run("invalid redirect URL is rejected without echoing its value", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "google-client-id")
		t.Setenv("GOOGLE_CLIENT_SECRET", "google-client-secret")
		for _, invalid := range []string{
			"ftp://example.test/callback",
			"/relative/callback",
			"https://user:private-google-secret@example.test/callback",
			"https://example.test/callback?next=/dashboard",
			"https://example.test/callback#fragment",
		} {
			t.Setenv("GOOGLE_REDIRECT_URL", invalid)
			_, err := Load()
			if err == nil {
				t.Fatalf("Load() accepted invalid GOOGLE_REDIRECT_URL %q", invalid)
			}
			if strings.Contains(err.Error(), "private-google-secret") || strings.Contains(err.Error(), invalid) {
				t.Fatalf("Load() error exposed GOOGLE_REDIRECT_URL value: %v", err)
			}
		}
	})
}

func TestLoadDokuConfiguration(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")
	t.Setenv("DOKU_PRODUCTION_CLIENT_ID", "test-client")
	t.Setenv("DOKU_PRODUCTION_SECRET_KEY", "test-secret")
	t.Setenv("DOKU_IS_PRODUCTION", "true")
	t.Setenv("ORDER_EXPIRY_HOURS", "12")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DokuClientID != "test-client" || cfg.DokuSecretKey != "test-secret" || !cfg.DokuIsProduction || cfg.OrderExpiryHours != 12 {
		t.Fatalf("DOKU config was not loaded from env")
	}

	for _, value := range []string{"maybe", "2"} {
		t.Run("invalid production "+value, func(t *testing.T) {
			t.Setenv("DOKU_IS_PRODUCTION", value)
			if _, err := Load(); err == nil {
				t.Fatal("Load() accepted invalid DOKU_IS_PRODUCTION")
			}
		})
	}
	for _, value := range []string{"0", "-1", "abc", "1000001"} {
		t.Run("invalid expiry "+value, func(t *testing.T) {
			t.Setenv("DOKU_IS_PRODUCTION", "false")
			t.Setenv("ORDER_EXPIRY_HOURS", value)
			if _, err := Load(); err == nil {
				t.Fatal("Load() accepted invalid ORDER_EXPIRY_HOURS")
			}
		})
	}
}

func TestLoadResolvesDokuCredentialsByMode(t *testing.T) {
	cases := []struct {
		name            string
		isProduction    string
		sandboxClientID string
		sandboxSecret   string
		prodClientID    string
		prodSecret      string
		wantClientID    string
		wantSecretKey   string
	}{
		{
			name:            "sandbox pair selected when production is false",
			isProduction:    "false",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "production-client",
			prodSecret:      "production-secret",
			wantClientID:    "sandbox-client",
			wantSecretKey:   "sandbox-secret",
		},
		{
			name:            "sandbox pair selected when production is absent",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "production-client",
			prodSecret:      "production-secret",
			wantClientID:    "sandbox-client",
			wantSecretKey:   "sandbox-secret",
		},
		{
			name:            "production pair selected when production is true",
			isProduction:    "true",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "production-client",
			prodSecret:      "production-secret",
			wantClientID:    "production-client",
			wantSecretKey:   "production-secret",
		},
		{
			name:         "sandbox pair empty yields empty credentials",
			isProduction: "false",
			prodClientID: "production-client",
			prodSecret:   "production-secret",
		},
		{
			name:            "production pair empty yields empty credentials",
			isProduction:    "true",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
		},
		{
			name:            "partial sandbox pair yields empty credentials",
			isProduction:    "false",
			sandboxClientID: "sandbox-client",
			prodClientID:    "production-client",
			prodSecret:      "production-secret",
		},
		{
			name:            "partial production pair yields empty credentials",
			isProduction:    "true",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "production-client",
		},
		{
			name:            "whitespace sandbox value yields empty credentials",
			isProduction:    "false",
			sandboxClientID: "  ",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "production-client",
			prodSecret:      "production-secret",
		},
		{
			name:            "whitespace production value yields empty credentials",
			isProduction:    "true",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "production-client",
			prodSecret:      "\t",
		},
		{
			name:            "selected sandbox pair values are trimmed",
			isProduction:    "false",
			sandboxClientID: "  sandbox-client  ",
			sandboxSecret:   "  sandbox-secret  ",
			wantClientID:    "sandbox-client",
			wantSecretKey:   "sandbox-secret",
		},
		{
			name:            "selected production pair values are trimmed",
			isProduction:    "true",
			sandboxClientID: "sandbox-client",
			sandboxSecret:   "sandbox-secret",
			prodClientID:    "  production-client  ",
			prodSecret:      "  production-secret  ",
			wantClientID:    "production-client",
			wantSecretKey:   "production-secret",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnvironment(t)
			t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")
			t.Setenv("DOKU_IS_PRODUCTION", tc.isProduction)
			t.Setenv("DOKU_SANDBOX_CLIENT_ID", tc.sandboxClientID)
			t.Setenv("DOKU_SANDBOX_SECRET_KEY", tc.sandboxSecret)
			t.Setenv("DOKU_PRODUCTION_CLIENT_ID", tc.prodClientID)
			t.Setenv("DOKU_PRODUCTION_SECRET_KEY", tc.prodSecret)

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.DokuClientID != tc.wantClientID || cfg.DokuSecretKey != tc.wantSecretKey {
				t.Fatalf("DOKU credentials = (%q, %q), want (%q, %q)", cfg.DokuClientID, cfg.DokuSecretKey, tc.wantClientID, tc.wantSecretKey)
			}
		})
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	setBaseEnvironment(t)
	t.Run("app environment", func(t *testing.T) {
		t.Setenv("APP_ENV", "staging")
		t.Setenv("HTTP_ADDR", "127.0.0.1:8080")

		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want invalid APP_ENV error")
		}
	})

	t.Run("HTTP address", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("HTTP_ADDR", "localhost:not-a-port")
		t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")

		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want invalid HTTP_ADDR error")
		}
	})

	t.Run("missing database URL", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("HTTP_ADDR", "127.0.0.1:8080")
		t.Setenv("DATABASE_URL", "")

		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want missing DATABASE_URL error")
		}
	})

	t.Run("invalid database URL does not expose value", func(t *testing.T) {
		const secretDSN = "postgres://private-user:private-password@["
		t.Setenv("APP_ENV", "development")
		t.Setenv("HTTP_ADDR", "127.0.0.1:8080")
		t.Setenv("DATABASE_URL", secretDSN)

		_, err := Load()
		if err == nil {
			t.Fatal("Load() error = nil, want invalid DATABASE_URL error")
		}
		if strings.Contains(err.Error(), secretDSN) || strings.Contains(err.Error(), "private-password") {
			t.Fatalf("Load() error exposed database credentials: %v", err)
		}
	})

	t.Run("invalid CORS origin", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("HTTP_ADDR", "127.0.0.1:8080")
		t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")
		t.Setenv("CORS_ALLOWED_ORIGINS", "https://mahasigma.cloud/path")

		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want invalid CORS origin error")
		}
	})
}

func TestLoadRejectsMissingOrShortSessionSecret(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")
	for _, value := range []string{"", "abcd", "not-hexadecimal"} {
		t.Setenv("SESSION_SECRET", value)
		if _, err := Load(); err == nil {
			t.Errorf("Load() accepted SESSION_SECRET with length %d", len(value))
		}
	}
}

func TestParseAllowedOriginsTrimsAndDeduplicates(t *testing.T) {
	origins, err := parseAllowedOrigins(" http://localhost:5173, https://mahasigma.cloud, http://localhost:5173 ")
	if err != nil {
		t.Fatalf("parseAllowedOrigins() error = %v", err)
	}
	if len(origins) != 2 || origins[0] != "http://localhost:5173" || origins[1] != "https://mahasigma.cloud" {
		t.Fatalf("parseAllowedOrigins() = %#v, want two unique origins", origins)
	}
}

func TestParseScoreWeights(t *testing.T) {
	weights, err := parseScoreWeights(" PU=1.5,PPU=2 ")
	if err != nil || weights["PU"] != 1.5 || weights["PPU"] != 2 {
		t.Fatalf("parseScoreWeights() = %#v, %v", weights, err)
	}
	for _, invalid := range []string{"PU", "PU=0", "PU=-1", "PU=NaN", "PU=1,PU=2", "=1", "PU=1001"} {
		if _, err := parseScoreWeights(invalid); err == nil {
			t.Errorf("parseScoreWeights(%q) accepted invalid value", invalid)
		}
	}
}

func setBaseEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("SESSION_SECRET", strings.Repeat("ab", 32))
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("RESEND_API_KEY", "")
	t.Setenv("EMAIL_FROM", "")
	t.Setenv("SCORE_WEIGHTS", "")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	t.Setenv("DOKU_PRODUCTION_CLIENT_ID", "")
	t.Setenv("DOKU_PRODUCTION_SECRET_KEY", "")
	t.Setenv("DOKU_IS_PRODUCTION", "")
	t.Setenv("ORDER_EXPIRY_HOURS", "")
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("GOOGLE_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_REDIRECT_URL", "")
	t.Setenv("PDF_TOOLS_ENABLED", "")
	t.Setenv("PDF_TOOLS_PYTHON", "")
	t.Setenv("PDF_TOOLS_SCRIPT", "")
	t.Setenv("PDF_TOOLS_DATA_DIR", "")
	t.Setenv("PDF_TOOLS_VISION_BASE_URL", "")
	t.Setenv("PDF_TOOLS_VISION_MODEL", "")
	t.Setenv("PDF_TOOLS_VISION_API_KEY", "")
}

func TestLoadPDFToolsDefaultsAndOptionality(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55432/mahasigma?sslmode=disable")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v; PDF tools must be optional at startup", err)
	}
	if cfg.PDFToolsEnabled {
		t.Fatal("PDFToolsEnabled = true, want false by default")
	}
	if cfg.PDFToolsPython != "/usr/bin/python3" {
		t.Errorf("PDFToolsPython = %q, want /usr/bin/python3", cfg.PDFToolsPython)
	}
	if cfg.PDFToolsScript != "/opt/mahasigma/tools/pdf/pdf_to_question_staging.py" {
		t.Errorf("PDFToolsScript = %q, want production default path", cfg.PDFToolsScript)
	}
	if cfg.PDFToolsDataDir != "/var/lib/mahasigma/pdf-tools" {
		t.Errorf("PDFToolsDataDir = %q, want /var/lib/mahasigma/pdf-tools", cfg.PDFToolsDataDir)
	}
	if cfg.PDFToolsVisionBaseURL != "" || cfg.PDFToolsVisionModel != "" || cfg.PDFToolsVisionAPIKey != "" {
		t.Error("PDF tools vision values must default to empty")
	}
	if cfg.PDFToolsInfraReady() || cfg.PDFToolsEnvProviderConfigured() {
		t.Fatal("disabled PDF tools with empty provider env must not be infra ready or env-configured")
	}
}

func TestLoadPDFToolsConfiguration(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("DATABASE_URL", "postgres://mahasigma:local-only@127.0.0.1:55435/mahasigma?sslmode=disable")

	t.Run("fully configured and enabled is ready", func(t *testing.T) {
		t.Setenv("PDF_TOOLS_ENABLED", "true")
		t.Setenv("PDF_TOOLS_PYTHON", " /opt/venv/bin/python3 ")
		t.Setenv("PDF_TOOLS_SCRIPT", " /opt/mahasigma/tools/pdf/pdf_to_question_staging.py ")
		t.Setenv("PDF_TOOLS_DATA_DIR", " /var/lib/mahasigma/pdf-tools ")
		t.Setenv("PDF_TOOLS_VISION_BASE_URL", " https://vision.example.test/v1 ")
		t.Setenv("PDF_TOOLS_VISION_MODEL", " provider/vision-model ")
		t.Setenv("PDF_TOOLS_VISION_API_KEY", " private-api-key-value ")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if !cfg.PDFToolsEnabled || !cfg.PDFToolsInfraReady() || !cfg.PDFToolsEnvProviderConfigured() {
			t.Fatal("fully configured PDF tools must be infra ready and have a complete env provider fallback")
		}
		envProvider := cfg.PDFToolsEnvProvider()
		if envProvider.BaseURL != "https://vision.example.test/v1" || envProvider.ModelName != "provider/vision-model" || envProvider.APIKey != "private-api-key-value" {
			t.Errorf("env provider mapping wrong: %+v", envProvider)
		}
		if cfg.PDFToolsPython != "/opt/venv/bin/python3" || cfg.PDFToolsDataDir != "/var/lib/mahasigma/pdf-tools" {
			t.Errorf("trimmed PDF tools paths not loaded: %q, %q", cfg.PDFToolsPython, cfg.PDFToolsDataDir)
		}
		if cfg.PDFToolsVisionBaseURL != "https://vision.example.test/v1" || cfg.PDFToolsVisionModel != "provider/vision-model" || cfg.PDFToolsVisionAPIKey != "private-api-key-value" {
			t.Error("trimmed PDF tools vision settings not loaded")
		}
	})

	t.Run("enabled without provider credentials is infra ready with incomplete env fallback", func(t *testing.T) {
		t.Setenv("PDF_TOOLS_ENABLED", "true")
		t.Setenv("PDF_TOOLS_VISION_BASE_URL", "https://vision.example.test/v1")
		t.Setenv("PDF_TOOLS_VISION_MODEL", "provider/vision-model")
		t.Setenv("PDF_TOOLS_VISION_API_KEY", "   ")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v; missing provider credentials must not fail", err)
		}
		if !cfg.PDFToolsEnabled || !cfg.PDFToolsInfraReady() {
			t.Fatal("enabled PDF tools with valid infra paths must be infra ready without provider credentials")
		}
		if cfg.PDFToolsEnvProviderConfigured() {
			t.Fatal("partial env provider settings must not count as configured")
		}
		if cfg.PDFToolsVisionAPIKey != "" {
			t.Error("whitespace-only API key must be treated as empty")
		}
	})

	t.Run("disabled with complete configuration is not infra ready", func(t *testing.T) {
		t.Setenv("PDF_TOOLS_ENABLED", "false")
		t.Setenv("PDF_TOOLS_VISION_BASE_URL", "https://vision.example.test/v1")
		t.Setenv("PDF_TOOLS_VISION_MODEL", "provider/vision-model")
		t.Setenv("PDF_TOOLS_VISION_API_KEY", "private-api-key-value")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.PDFToolsInfraReady() {
			t.Fatal("disabled PDF tools must not be infra ready")
		}
		if !cfg.PDFToolsEnvProviderConfigured() {
			t.Fatal("complete env fallback values should still be reported as configured")
		}
	})

	t.Run("invalid boolean is rejected without echoing values", func(t *testing.T) {
		t.Setenv("PDF_TOOLS_ENABLED", "yes-please")
		t.Setenv("PDF_TOOLS_VISION_API_KEY", "private-api-key-value")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() accepted invalid PDF_TOOLS_ENABLED")
		}
		if strings.Contains(err.Error(), "private-api-key-value") || strings.Contains(err.Error(), "yes-please") {
			t.Fatalf("Load() error exposed environment values: %v", err)
		}
	})
}
