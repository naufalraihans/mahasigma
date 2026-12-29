package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testClientID = "test-client-id"
	testSecret   = "test-secret-key"
)

func TestBuildCreatePaymentBodyOmitsPaymentMethods(t *testing.T) {
	raw, err := BuildCreatePaymentBody("MS-20261218-ABC123", 25000, "https://mahasigma.cloud/transaksi", 1440, "user@example.test")
	if err != nil {
		t.Fatalf("BuildCreatePaymentBody error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	order := decoded["order"].(map[string]any)
	payment := decoded["payment"].(map[string]any)
	customer := decoded["customer"].(map[string]any)
	if order["invoice_number"] != "MS-20261218-ABC123" || order["amount"].(float64) != 25000 || order["callback_url"] != "https://mahasigma.cloud/transaksi" {
		t.Fatalf("unexpected order payload: %#v", order)
	}
	if payment["payment_due_date"].(float64) != 1440 {
		t.Fatalf("unexpected payment payload: %#v", payment)
	}
	if _, exists := payment["payment_method_types"]; exists {
		t.Fatal("payment_method_types must be omitted")
	}
	if customer["email"] != "user@example.test" {
		t.Fatalf("unexpected customer payload: %#v", customer)
	}
}

func TestDOKUCreatePaymentSignsExactRawBodyAndParsesExpiry(t *testing.T) {
	rawBody, err := BuildCreatePaymentBody("MS-20261218-ABC123", 25000, "https://mahasigma.cloud/transaksi", 1440, "user@example.test")
	if err != nil {
		t.Fatal("build body")
	}
	var captured *http.Request
	var capturedBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Clone(context.Background())
		capturedBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"payment":{"token_id":"tok-123","url":"https://sandbox.doku.com/pay/tok-123","expired_date":"20261218153045"}}}`))
	}))
	defer server.Close()

	gateway := NewDOKUWithBaseURL(testClientID, testSecret, server.URL, server.Client())
	result, err := gateway.CreatePayment(context.Background(), "req-123", rawBody)
	if err != nil {
		t.Fatalf("CreatePayment error: %v", err)
	}
	if result.TokenID != "tok-123" || result.URL != "https://sandbox.doku.com/pay/tok-123" {
		t.Fatalf("unexpected result: %+v", result)
	}
	wantExpiry := time.Date(2026, 12, 18, 15, 30, 45, 0, time.FixedZone("GMT+7", 7*3600))
	if result.ExpiredAt == nil || !result.ExpiredAt.Equal(wantExpiry) {
		t.Fatalf("expired_at = %v, want %v", result.ExpiredAt, wantExpiry)
	}
	if captured == nil {
		t.Fatal("fake server did not receive request")
	}
	if captured.Method != http.MethodPost || captured.URL.Path != "/checkout/v1/payment" {
		t.Fatalf("request = %s %s", captured.Method, captured.URL.Path)
	}
	if !bytes.Equal(capturedBody, rawBody) {
		t.Fatalf("sent body differs from stored raw body")
	}
	if got := captured.Header.Get("Client-Id"); got != testClientID {
		t.Fatalf("Client-Id = %q", got)
	}
	if got := captured.Header.Get("Request-Id"); got != "req-123" {
		t.Fatalf("Request-Id = %q", got)
	}
	if got := captured.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	timestamp := captured.Header.Get("Request-Timestamp")
	if _, err := time.Parse("2006-01-02T15:04:05Z", timestamp); err != nil {
		t.Fatalf("Request-Timestamp %q invalid: %v", timestamp, err)
	}
	digest := sha256.Sum256(rawBody)
	components := "Client-Id:" + testClientID + "\n" +
		"Request-Id:req-123\n" +
		"Request-Timestamp:" + timestamp + "\n" +
		"Request-Target:/checkout/v1/payment\n" +
		"Digest:" + base64.StdEncoding.EncodeToString(digest[:])
	mac := hmac.New(sha256.New, []byte(testSecret))
	_, _ = mac.Write([]byte(components))
	wantSignature := "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if got := captured.Header.Get("Signature"); got != wantSignature {
		t.Fatalf("Signature = %q, want %q", got, wantSignature)
	}
}

func TestDOKUCreatePaymentFailureClassification(t *testing.T) {
	rawBody := []byte(`{"order":{"invoice_number":"MS-20261218-ABC123","amount":25000}}`)
	t.Run("409 replay success", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"response":{"payment":{"token_id":"tok","url":"https://pay"}}}`))
		}))
		defer server.Close()
		result, err := NewDOKUWithBaseURL(testClientID, testSecret, server.URL, server.Client()).CreatePayment(context.Background(), "req", rawBody)
		if err != nil || result.TokenID != "tok" || result.URL != "https://pay" {
			t.Fatalf("409 replay result=%+v err=%v", result, err)
		}
	})
	t.Run("409 without token stays invalid response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error_messages":["duplicate"]}`))
		}))
		defer server.Close()
		_, err := NewDOKUWithBaseURL(testClientID, testSecret, server.URL, server.Client()).CreatePayment(context.Background(), "req", rawBody)
		if !errors.Is(err, ErrInvalidResponse) {
			t.Fatalf("error = %v, want ErrInvalidResponse", err)
		}
	})
	for _, test := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{name: "400 rejected", status: http.StatusBadRequest, body: `{"error_messages":["bad"]}`, want: ErrRejected},
		{name: "500 unavailable", status: http.StatusInternalServerError, body: `oops`, want: ErrUnavailable},
		{name: "200 missing token", status: http.StatusOK, body: `{"response":{"payment":{"url":"https://pay"}}}`, want: ErrInvalidResponse},
		{name: "200 invalid json", status: http.StatusOK, body: `not-json`, want: ErrInvalidResponse},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := NewDOKUWithBaseURL(testClientID, testSecret, server.URL, server.Client()).CreatePayment(context.Background(), "req", rawBody)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
	t.Run("timeout unavailable", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(100 * time.Millisecond)
			_, _ = w.Write([]byte(`{"response":{"payment":{"token_id":"t","url":"u"}}}`))
		}))
		defer server.Close()
		client := server.Client()
		client.Timeout = 20 * time.Millisecond
		_, err := NewDOKUWithBaseURL(testClientID, testSecret, server.URL, client).CreatePayment(context.Background(), "req", rawBody)
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("timeout error = %v, want ErrUnavailable", err)
		}
	})
	t.Run("missing credentials", func(t *testing.T) {
		gateway := NewDOKU("", "", false)
		if gateway.Configured() {
			t.Fatal("gateway with missing credentials must not be configured")
		}
		if _, err := gateway.CreatePayment(context.Background(), "req", rawBody); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("create error = %v, want ErrNotConfigured", err)
		}
		if _, err := gateway.CheckStatus(context.Background(), "MS-20261218-ABC123"); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("status error = %v, want ErrNotConfigured", err)
		}
		if gateway.VerifyWebhookSignature(testClientID, "r", "t", "s", rawBody) {
			t.Fatal("unconfigured webhook verification must fail")
		}
	})
}

func TestDOKUCheckStatusSignatureAndTolerantParsing(t *testing.T) {
	var serverErr error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/orders/v1/status/MS-20261218-ABC123" {
			serverErr = errors.New("unexpected method/path")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Content-Type") != "" {
			// GET has no body; Content-Type is not required.
		}
		timestamp := r.Header.Get("Request-Timestamp")
		requestID := r.Header.Get("Request-Id")
		components := "Client-Id:" + testClientID + "\n" +
			"Request-Id:" + requestID + "\n" +
			"Request-Timestamp:" + timestamp + "\n" +
			"Request-Target:/orders/v1/status/MS-20261218-ABC123"
		mac := hmac.New(sha256.New, []byte(testSecret))
		_, _ = mac.Write([]byte(components))
		want := "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if r.Header.Get("Signature") != want {
			serverErr = errors.New("signature mismatch: got " + r.Header.Get("Signature") + " want " + want)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"order":{"amount":"20000.00"},"transaction":{"status":"SUCCESS"}}`))
	}))
	defer server.Close()

	gateway := NewDOKUWithBaseURL(testClientID, testSecret, server.URL, server.Client())
	result, err := gateway.CheckStatus(context.Background(), "MS-20261218-ABC123")
	if err != nil {
		t.Fatalf("CheckStatus error: %v", err)
	}
	if serverErr != nil {
		t.Fatalf("fake server error: %v", serverErr)
	}
	if result.Status != "SUCCESS" || result.Amount == nil || result.Amount.RatString() != "20000" {
		t.Fatalf("result = %+v amount=%v", result, result.Amount)
	}
	if status := rStatusOf(t, server, testClientID, testSecret, http.StatusOK, `{"order":{"amount":20000,"status":"EXPIRED"}}`); status.Status != "EXPIRED" || status.Amount == nil {
		t.Fatalf("order.status fallback result = %+v", status)
	}
	if status := rStatusOf(t, server, testClientID, testSecret, http.StatusOK, `{"order":{"amount":"20000.00"},"transaction":{"status":"PENDING"}}`); status.Status != "PENDING" || status.Amount == nil {
		t.Fatalf("pending result = %+v", status)
	}
	if status := rStatusOf(t, server, testClientID, testSecret, http.StatusOK, `{"order":{}}`); status.Status != "" || status.Amount != nil {
		t.Fatalf("missing fields result = %+v", status)
	}
	if status := rStatusOf(t, server, testClientID, testSecret, http.StatusNotFound, `{}`); !status.NotFound {
		t.Fatalf("404 result = %+v, want NotFound", status)
	}
	serverErr = nil
	server500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server500.Close()
	if _, err := NewDOKUWithBaseURL(testClientID, testSecret, server500.URL, server500.Client()).CheckStatus(context.Background(), "MS-20261218-ABC123"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("500 status error = %v, want ErrUnavailable", err)
	}
}

// rStatusOf starts a dedicated status stub returning the given response.
func rStatusOf(t *testing.T, _ *httptest.Server, clientID, secret string, code int, body string) CheckStatusResult {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	result, err := NewDOKUWithBaseURL(clientID, secret, server.URL, server.Client()).CheckStatus(context.Background(), "MS-20261218-ABC123")
	if err != nil {
		t.Fatalf("CheckStatus(%d, %s) error: %v", code, body, err)
	}
	return result
}

func TestVerifyWebhookSignature(t *testing.T) {
	gateway := NewDOKU(testClientID, testSecret, false)
	raw := []byte(`{"order":{"invoice_number":"MS-20261218-ABC123","amount":"20000.00"},"transaction":{"status":"SUCCESS"}}`)
	digest := sha256.Sum256(raw)
	components := "Client-Id:" + testClientID + "\n" +
		"Request-Id:req-webhook\n" +
		"Request-Timestamp:2026-12-18T08:00:00Z\n" +
		"Request-Target:/webhooks/doku\n" +
		"Digest:" + base64.StdEncoding.EncodeToString(digest[:])
	mac := hmac.New(sha256.New, []byte(testSecret))
	_, _ = mac.Write([]byte(components))
	signature := "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))

	if !gateway.VerifyWebhookSignature(testClientID, "req-webhook", "2026-12-18T08:00:00Z", signature, raw) {
		t.Fatal("valid webhook signature was rejected")
	}
	if gateway.VerifyWebhookSignature("other-client", "req-webhook", "2026-12-18T08:00:00Z", signature, raw) {
		t.Fatal("wrong Client-Id was accepted")
	}
	if gateway.VerifyWebhookSignature(testClientID, "req-webhook", "2026-12-18T08:00:00Z", signature, append(raw, ' ')) {
		t.Fatal("mutated body was accepted")
	}
	if gateway.VerifyWebhookSignature(testClientID, "req-webhook", "2026-12-18T08:00:00Z", "HMACSHA256=bad", raw) {
		t.Fatal("wrong signature was accepted")
	}
	if gateway.VerifyWebhookSignature("", "req-webhook", "2026-12-18T08:00:00Z", signature, raw) ||
		gateway.VerifyWebhookSignature(testClientID, "", "2026-12-18T08:00:00Z", signature, raw) ||
		gateway.VerifyWebhookSignature(testClientID, "req-webhook", "", signature, raw) ||
		gateway.VerifyWebhookSignature(testClientID, "req-webhook", "2026-12-18T08:00:00Z", "", raw) {
		t.Fatal("missing webhook header was accepted")
	}
}

func TestParseAmountTolerant(t *testing.T) {
	valid := map[string]string{
		`20000`:       "20000",
		`20000.0`:     "20000",
		`20000.00`:    "20000",
		`"20000.00"`:  "20000",
		`" 20000.5 "`: "40001/2",
		`"1e4"`:       "10000",
		`"20000.000"`: "20000",
		`"+20000"`:    "20000",
		`"0"`:         "0",
	}
	for raw, want := range valid {
		amount, ok := ParseAmountRaw(json.RawMessage(raw))
		if !ok || amount == nil || amount.RatString() != want {
			t.Errorf("ParseAmountRaw(%s) = %v, %v; want %s", raw, amount, ok, want)
		}
	}
	for _, raw := range []string{``, `null`, `"abc"`, `"1/2"`, `"NaN"`, `{}`, `[]`, `"20000,00"`, `true`} {
		if amount, ok := ParseAmountRaw(json.RawMessage(raw)); ok || amount != nil {
			t.Errorf("ParseAmountRaw(%s) = %v, %v; want invalid", raw, amount, ok)
		}
	}
	if _, ok := ParseAmountText(strings.Repeat("9", 10)); !ok {
		t.Fatal("large integer should parse")
	}
}
