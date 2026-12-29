package config

import (
	"encoding/hex"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"mahasigma/backend/internal/pdfjobs"
	"mahasigma/backend/internal/timezone"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config contains the settings needed to start the API process.
type Config struct {
	AppEnv                string
	HTTPAddr              string
	AllowedOrigins        []string
	SessionSecret         []byte
	PublicBaseURL         string
	ResendAPIKey          string
	EmailFrom             string
	GoogleClientID        string
	GoogleClientSecret    string
	GoogleRedirectURL     string
	UploadDir             string
	ScoreWeights          map[string]float64
	DokuClientID          string
	DokuSecretKey         string
	DokuIsProduction      bool
	OrderExpiryHours      int
	PDFToolsEnabled       bool
	PDFToolsPython        string
	PDFToolsScript        string
	PDFToolsDataDir       string
	PDFToolsVisionBaseURL string
	PDFToolsVisionModel   string
	PDFToolsVisionAPIKey  string
	PoolConfig            *pgxpool.Config
}

// Load reads the process environment and applies the documented local defaults.
func Load() (Config, error) {
	cfg := Config{
		AppEnv:    envOrDefault("APP_ENV", "development"),
		HTTPAddr:  envOrDefault("HTTP_ADDR", "127.0.0.1:8080"),
		UploadDir: envOrDefault("UPLOAD_DIR", "uploads"),
	}

	if cfg.AppEnv != "development" && cfg.AppEnv != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production")
	}

	if err := validateHTTPAddr(cfg.HTTPAddr); err != nil {
		return Config{}, err
	}

	sessionSecret, err := hex.DecodeString(strings.TrimSpace(os.Getenv("SESSION_SECRET")))
	if err != nil || len(sessionSecret) < 32 {
		return Config{}, fmt.Errorf("SESSION_SECRET must be at least 32 bytes encoded as hexadecimal")
	}
	cfg.SessionSecret = sessionSecret

	cfg.PublicBaseURL = envOrDefault("PUBLIC_BASE_URL", "https://mahasigma.cloud")
	baseURL, err := url.Parse(cfg.PublicBaseURL)
	if err != nil || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" || baseURL.User != nil || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return Config{}, fmt.Errorf("PUBLIC_BASE_URL must be an absolute HTTP(S) URL")
	}
	cfg.PublicBaseURL = strings.TrimRight(cfg.PublicBaseURL, "/")
	cfg.ResendAPIKey = os.Getenv("RESEND_API_KEY")
	cfg.EmailFrom = os.Getenv("EMAIL_FROM")
	cfg.GoogleClientID = strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID"))
	cfg.GoogleClientSecret = strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET"))
	cfg.GoogleRedirectURL = strings.TrimSpace(os.Getenv("GOOGLE_REDIRECT_URL"))
	if cfg.GoogleRedirectURL != "" {
		if err := validateGoogleRedirectURL(cfg.GoogleRedirectURL); err != nil {
			return Config{}, err
		}
	}
	cfg.ScoreWeights, err = parseScoreWeights(os.Getenv("SCORE_WEIGHTS"))
	if err != nil {
		return Config{}, err
	}

	cfg.DokuIsProduction, err = parseBoolDefault(os.Getenv("DOKU_IS_PRODUCTION"), false)
	if err != nil {
		return Config{}, fmt.Errorf("DOKU_IS_PRODUCTION must be a boolean")
	}
	cfg.DokuClientID, cfg.DokuSecretKey = resolveDokuCredentials(
		cfg.DokuIsProduction,
		os.Getenv("DOKU_SANDBOX_CLIENT_ID"),
		os.Getenv("DOKU_SANDBOX_SECRET_KEY"),
		os.Getenv("DOKU_PRODUCTION_CLIENT_ID"),
		os.Getenv("DOKU_PRODUCTION_SECRET_KEY"),
	)
	cfg.OrderExpiryHours, err = parseOrderExpiryHours(os.Getenv("ORDER_EXPIRY_HOURS"))
	if err != nil {
		return Config{}, err
	}

	// Admin PDF tools are optional. An unconfigured or partially configured
	// feature never blocks API startup. PDF_TOOLS_ENABLED plus valid infra paths
	// starts the worker and settings endpoints; vision provider credentials are
	// managed by admins (encrypted in PostgreSQL) with env values as fallback.
	cfg.PDFToolsEnabled, err = parseBoolDefault(os.Getenv("PDF_TOOLS_ENABLED"), false)
	if err != nil {
		return Config{}, fmt.Errorf("PDF_TOOLS_ENABLED must be a boolean")
	}
	cfg.PDFToolsPython = trimmedEnvOrDefault("PDF_TOOLS_PYTHON", "/usr/bin/python3")
	cfg.PDFToolsScript = trimmedEnvOrDefault("PDF_TOOLS_SCRIPT", "/opt/mahasigma/tools/pdf/pdf_to_question_staging.py")
	cfg.PDFToolsDataDir = trimmedEnvOrDefault("PDF_TOOLS_DATA_DIR", "/var/lib/mahasigma/pdf-tools")
	cfg.PDFToolsVisionBaseURL = strings.TrimSpace(os.Getenv("PDF_TOOLS_VISION_BASE_URL"))
	cfg.PDFToolsVisionModel = strings.TrimSpace(os.Getenv("PDF_TOOLS_VISION_MODEL"))
	cfg.PDFToolsVisionAPIKey = strings.TrimSpace(os.Getenv("PDF_TOOLS_VISION_API_KEY"))

	allowedOrigins, err := parseAllowedOrigins(envOrDefault("CORS_ALLOWED_ORIGINS", "http://localhost:5173"))
	if err != nil {
		return Config{}, err
	}
	cfg.AllowedOrigins = allowedOrigins

	databaseURL := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// Do not include the parser error: it can contain connection details.
		return Config{}, fmt.Errorf("DATABASE_URL must be a valid PostgreSQL connection string")
	}
	cfg.PoolConfig = poolConfig
	cfg.PoolConfig.ConnConfig.RuntimeParams["timezone"] = timezone.PostgreSQLLocation

	return cfg, nil
}

func parseScoreWeights(value string) (map[string]float64, error) {
	weights := make(map[string]float64)
	if strings.TrimSpace(value) == "" {
		return weights, nil
	}
	for _, entry := range strings.Split(value, ",") {
		parts := strings.Split(strings.TrimSpace(entry), "=")
		if len(parts) != 2 {
			return nil, fmt.Errorf("SCORE_WEIGHTS must use SUBTEST=WEIGHT entries")
		}
		subtest := strings.TrimSpace(parts[0])
		weight, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if subtest == "" || err != nil || math.IsNaN(weight) || math.IsInf(weight, 0) || weight <= 0 || weight > 1000 {
			return nil, fmt.Errorf("SCORE_WEIGHTS entries need a subtest and a weight between 0 and 1000")
		}
		if _, exists := weights[subtest]; exists {
			return nil, fmt.Errorf("SCORE_WEIGHTS subtests must be unique")
		}
		weights[subtest] = weight
	}
	return weights, nil
}

func parseAllowedOrigins(value string) ([]string, error) {
	origins := make([]string, 0)
	seen := make(map[string]struct{})
	for _, candidate := range strings.Split(value, ",") {
		origin := strings.TrimSpace(candidate)
		if origin == "" {
			continue
		}

		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must contain only HTTP(S) origins")
		}

		canonical := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
		if _, exists := seen[canonical]; exists {
			continue
		}
		seen[canonical] = struct{}{}
		origins = append(origins, canonical)
	}
	if len(origins) == 0 {
		return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must contain at least one origin")
	}
	return origins, nil
}

// GoogleOAuthConfigured reports whether all three Google OAuth settings are non-empty.
// A partial configuration is treated as not configured so the API still starts and
// the Google auth endpoint redirects with google_error=not_configured.
func (c Config) GoogleOAuthConfigured() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && c.GoogleRedirectURL != ""
}

// PDFToolsInfraReady reports whether the admin PDF tools feature is enabled
// with usable subprocess/storage infrastructure paths. Vision provider
// credentials are NOT required here: admins can configure them from the admin
// UI (stored encrypted in PostgreSQL), with env values acting as fallback.
func (c Config) PDFToolsInfraReady() bool {
	return c.PDFToolsEnabled &&
		c.PDFToolsPython != "" &&
		c.PDFToolsScript != "" &&
		c.PDFToolsDataDir != ""
}

// PDFToolsEnvProvider returns vision provider settings from the process
// environment. They are used only when no database settings row exists.
func (c Config) PDFToolsEnvProvider() pdfjobs.ProviderConfig {
	return pdfjobs.ProviderConfig{
		BaseURL:   c.PDFToolsVisionBaseURL,
		ModelName: c.PDFToolsVisionModel,
		APIKey:    c.PDFToolsVisionAPIKey,
	}
}

// PDFToolsEnvProviderConfigured reports whether env fallback provider settings
// are complete.
func (c Config) PDFToolsEnvProviderConfigured() bool {
	return c.PDFToolsEnvProvider().Complete()
}

func validateGoogleRedirectURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("GOOGLE_REDIRECT_URL must be an absolute HTTP(S) URL without query or fragment")
	}
	return nil
}

func resolveDokuCredentials(isProduction bool, sandboxClientID, sandboxSecretKey, productionClientID, productionSecretKey string) (string, string) {
	clientID, secretKey := sandboxClientID, sandboxSecretKey
	if isProduction {
		clientID, secretKey = productionClientID, productionSecretKey
	}
	clientID = strings.TrimSpace(clientID)
	secretKey = strings.TrimSpace(secretKey)
	if clientID == "" || secretKey == "" {
		return "", ""
	}
	return clientID, secretKey
}

func parseBoolDefault(value string, fallback bool) (bool, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return strconv.ParseBool(strings.TrimSpace(value))
}

func parseOrderExpiryHours(value string) (int, error) {
	if strings.TrimSpace(value) == "" {
		return 24, nil
	}
	hours, err := strconv.Atoi(strings.TrimSpace(value))
	// Keep the value representable both as minutes in a JSON integer and as a time.Duration.
	if err != nil || hours <= 0 || hours > 1_000_000 {
		return 0, fmt.Errorf("ORDER_EXPIRY_HOURS must be a positive integer")
	}
	return hours, nil
}

func trimmedEnvOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func validateHTTPAddr(addr string) error {
	if _, port, err := net.SplitHostPort(addr); err != nil {
		return fmt.Errorf("HTTP_ADDR must be a host:port address")
	} else if portNumber, err := strconv.Atoi(port); err != nil || portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("HTTP_ADDR must use a port between 1 and 65535")
	}
	return nil
}
