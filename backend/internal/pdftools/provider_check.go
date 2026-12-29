package pdftools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// ProviderTestTimeout bounds one connectivity check (connect + response body).
	ProviderTestTimeout = 20 * time.Second

	providerTestMaxTokens       = 256
	providerTestPrompt          = "Reply only: OK"
	providerTestMaxResponseBody = 1 << 20
)

// Safe provider connectivity test codes returned to admins. None of them carry
// provider response bodies or credentials.
const (
	ProviderCodeConnected       = "CONNECTED"
	ProviderCodeAuthFailed      = "PROVIDER_AUTH_FAILED"
	ProviderCodeModelNotFound   = "PROVIDER_MODEL_NOT_FOUND"
	ProviderCodeRateLimited     = "PROVIDER_RATE_LIMITED"
	ProviderCodeUnavailable     = "PROVIDER_UNAVAILABLE"
	ProviderCodeUnreachable     = "PROVIDER_UNREACHABLE"
	ProviderCodeInvalidResponse = "PROVIDER_INVALID_RESPONSE"
)

// Fixed safe messages per connectivity test code.
const (
	ProviderMessageConnected       = "Terhubung ke provider AI."
	ProviderMessageConnectedEmpty  = "Terhubung, tetapi model tidak mengembalikan konten dalam batas uji."
	ProviderMessageAuthFailed      = "API key ditolak provider."
	ProviderMessageModelNotFound   = "Model tidak ditemukan di provider."
	ProviderMessageRateLimited     = "Provider membatasi laju permintaan (rate limit)."
	ProviderMessageUnavailable     = "Provider sedang tidak tersedia."
	ProviderMessageUnreachable     = "Provider tidak dapat dihubungi."
	ProviderMessageInvalidResponse = "Provider mengembalikan respons yang tidak valid."
)

// SettingsTestInput is the admin input for POST /v1/admin/pdf-tools/settings/test.
// Empty fields fall back to the effective configuration (DB, then env).
type SettingsTestInput struct {
	BaseURL   string
	ModelName string
	APIKey    string
}

// SettingsTestResult is the safe outcome of a connectivity check. It never
// contains the API key, provider response body, or provider-supplied text.
type SettingsTestResult struct {
	OK        bool
	Code      string
	Message   string
	LatencyMS int
	ModelName string
}

var errProviderRedirectBlocked = errors.New("provider redirects are not allowed")

// ProviderTester performs one minimal OpenAI-compatible chat completion request.
type ProviderTester struct {
	// Client is injectable for tests. Production leaves it nil, which uses
	// net/http's default transport with TLS certificate verification enabled.
	Client  *http.Client
	Timeout time.Duration
}

type providerChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type providerChatRequest struct {
	Model       string                `json:"model"`
	Messages    []providerChatMessage `json:"messages"`
	MaxTokens   int                   `json:"max_tokens"`
	Temperature float64               `json:"temperature"`
}

// Check calls {base_url}/chat/completions with a tiny prompt and maps the
// outcome to a fixed safe code/message. It never logs or embeds the API key,
// provider response body, or provider error text.
func (t ProviderTester) Check(ctx context.Context, baseURL, modelName, apiKey string) SettingsTestResult {
	timeout := t.Timeout
	if timeout <= 0 {
		timeout = ProviderTestTimeout
	}
	client := t.httpClient(timeout)

	start := time.Now()
	result := t.check(ctx, client, timeout, baseURL, modelName, apiKey)
	latency := time.Since(start).Milliseconds()
	if latency < 0 {
		latency = 0
	}
	result.LatencyMS = int(latency)
	result.ModelName = modelName
	return result
}

func (t ProviderTester) httpClient(timeout time.Duration) *http.Client {
	var client http.Client
	if t.Client != nil {
		client = *t.Client
	}
	if client.Timeout <= 0 || client.Timeout > timeout {
		client.Timeout = timeout
	}
	// Never follow redirects (prevents credentials from being forwarded or
	// looped); a redirect surfaces as a client error -> PROVIDER_UNREACHABLE.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errProviderRedirectBlocked
	}
	return &client
}

func (t ProviderTester) check(ctx context.Context, client *http.Client, timeout time.Duration, baseURL, modelName, apiKey string) SettingsTestResult {
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload, err := json.Marshal(providerChatRequest{
		Model:       modelName,
		Messages:    []providerChatMessage{{Role: "user", Content: providerTestPrompt}},
		MaxTokens:   providerTestMaxTokens,
		Temperature: 0,
	})
	if err != nil {
		return providerFailure(ProviderCodeInvalidResponse, ProviderMessageInvalidResponse)
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return providerFailure(ProviderCodeUnreachable, ProviderMessageUnreachable)
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return providerFailure(ProviderCodeUnreachable, ProviderMessageUnreachable)
	}
	defer func() { _ = response.Body.Close() }()

	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return providerFailure(ProviderCodeAuthFailed, ProviderMessageAuthFailed)
	case response.StatusCode == http.StatusNotFound:
		return providerFailure(ProviderCodeModelNotFound, ProviderMessageModelNotFound)
	case response.StatusCode == http.StatusTooManyRequests:
		return providerFailure(ProviderCodeRateLimited, ProviderMessageRateLimited)
	case response.StatusCode >= 500:
		return providerFailure(ProviderCodeUnavailable, ProviderMessageUnavailable)
	case response.StatusCode != http.StatusOK:
		return providerFailure(ProviderCodeInvalidResponse, ProviderMessageInvalidResponse)
	}

	data, readErr := io.ReadAll(io.LimitReader(response.Body, providerTestMaxResponseBody+1))
	if readErr != nil {
		return providerFailure(ProviderCodeUnreachable, ProviderMessageUnreachable)
	}
	if len(data) > providerTestMaxResponseBody {
		return providerFailure(ProviderCodeInvalidResponse, ProviderMessageInvalidResponse)
	}
	contentPresent, valid := parseProviderChatCompletion(data)
	if !valid {
		return providerFailure(ProviderCodeInvalidResponse, ProviderMessageInvalidResponse)
	}
	if !contentPresent {
		return SettingsTestResult{OK: true, Code: ProviderCodeConnected, Message: ProviderMessageConnectedEmpty}
	}
	return SettingsTestResult{OK: true, Code: ProviderCodeConnected, Message: ProviderMessageConnected}
}

func providerFailure(code, message string) SettingsTestResult {
	return SettingsTestResult{OK: false, Code: code, Message: message}
}

// parseProviderChatCompletion accepts only a JSON object. Missing/empty
// choices count as a connected-but-empty response; malformed JSON or a
// non-object body is invalid.
func parseProviderChatCompletion(data []byte) (contentPresent bool, valid bool) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false, false
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return false, false
	}
	for _, choice := range parsed.Choices {
		if providerContentNonEmpty(choice.Message.Content) {
			return true, true
		}
	}
	return false, true
}

func providerContentNonEmpty(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(text) != ""
	}
	// Some OpenAI-compatible providers return content as an array of parts.
	var parts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		for _, part := range parts {
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		}
	}
	return false
}
