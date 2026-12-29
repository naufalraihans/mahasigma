package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mahasigma/backend/internal/timezone"
)

const (
	dokuSandboxBaseURL     = "https://api-sandbox.doku.com"
	dokuProductionBaseURL  = "https://api.doku.com"
	dokuCreateTarget       = "/checkout/v1/payment"
	dokuWebhookTarget      = "/webhooks/doku"
	dokuStatusTargetBase   = "/orders/v1/status/"
	requestTimestampLayout = "2006-01-02T15:04:05Z"
	dokuHTTPTimeout        = 15 * time.Second
	maxDOKUResponseBody    = 1 << 20
)

var (
	ErrNotConfigured   = errors.New("DOKU credentials are not configured")
	ErrRejected        = errors.New("DOKU rejected the request")
	ErrUnavailable     = errors.New("DOKU is unavailable")
	ErrInvalidResponse = errors.New("DOKU returned an invalid response")
)

// DOKU implements DOKU Checkout create-payment and check-status calls plus
// webhook signature verification using only the standard library.
type DOKU struct {
	clientID          string
	secretKey         string
	baseURL           string
	client            *http.Client
	now               func() time.Time
	generateRequestID func() (string, error)
}

type CreateResult struct {
	TokenID   string
	URL       string
	ExpiredAt *time.Time
}

type CheckStatusResult struct {
	Status   string
	Amount   *big.Rat
	NotFound bool
}

func NewDOKU(clientID, secretKey string, production bool) *DOKU {
	baseURL := dokuSandboxBaseURL
	if production {
		baseURL = dokuProductionBaseURL
	}
	client := &http.Client{
		Timeout: dokuHTTPTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return NewDOKUWithBaseURL(clientID, secretKey, baseURL, client)
}

// NewDOKUWithBaseURL is the test-friendly constructor that lets callers inject
// a local gateway base URL and HTTP client without changing public env names.
func NewDOKUWithBaseURL(clientID, secretKey, baseURL string, client *http.Client) *DOKU {
	if client == nil {
		client = &http.Client{
			Timeout: dokuHTTPTimeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &DOKU{
		clientID:          strings.TrimSpace(clientID),
		secretKey:         secretKey,
		baseURL:           strings.TrimRight(baseURL, "/"),
		client:            client,
		now:               time.Now,
		generateRequestID: NewRequestID,
	}
}

func (d *DOKU) Configured() bool {
	return d != nil && d.clientID != "" && d.secretKey != ""
}

func NewRequestID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(raw[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32], nil
}

type createPaymentPayload struct {
	Order    createOrderPayload    `json:"order"`
	Payment  createPaymentDetails  `json:"payment"`
	Customer createCustomerPayload `json:"customer"`
}

type createOrderPayload struct {
	InvoiceNumber string `json:"invoice_number"`
	Amount        int    `json:"amount"`
	CallbackURL   string `json:"callback_url"`
}

type createPaymentDetails struct {
	PaymentDueDate int `json:"payment_due_date"`
}

type createCustomerPayload struct {
	Email string `json:"email"`
}

// BuildCreatePaymentBody builds the exact JSON bytes sent to DOKU Checkout
// once; the same bytes are persisted and reused on retries.
func BuildCreatePaymentBody(orderCode string, amount int, callbackURL string, dueMinutes int, customerEmail string) ([]byte, error) {
	payload := createPaymentPayload{}
	payload.Order.InvoiceNumber = orderCode
	payload.Order.Amount = amount
	payload.Order.CallbackURL = callbackURL
	payload.Payment.PaymentDueDate = dueMinutes
	payload.Customer.Email = customerEmail
	return json.Marshal(payload)
}

func (d *DOKU) CreatePayment(ctx context.Context, requestID string, rawBody []byte) (CreateResult, error) {
	if !d.Configured() {
		return CreateResult{}, ErrNotConfigured
	}
	if strings.TrimSpace(requestID) == "" || len(rawBody) == 0 {
		return CreateResult{}, ErrRejected
	}
	timestamp := d.now().UTC().Format(requestTimestampLayout)
	signature := signRequest(d.secretKey, d.clientID, requestID, timestamp, dokuCreateTarget, rawBody, true)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+dokuCreateTarget, bytes.NewReader(rawBody))
	if err != nil {
		return CreateResult{}, ErrUnavailable
	}
	request.Header.Set("Client-Id", d.clientID)
	request.Header.Set("Request-Id", requestID)
	request.Header.Set("Request-Timestamp", timestamp)
	request.Header.Set("Signature", signature)
	request.Header.Set("Content-Type", "application/json")

	response, err := d.client.Do(request)
	if err != nil {
		return CreateResult{}, ErrUnavailable
	}
	defer response.Body.Close()
	body, err := readLimited(response.Body)
	if err != nil {
		return CreateResult{}, ErrUnavailable
	}
	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		return parseCreateResult(body)
	case response.StatusCode == http.StatusConflict:
		return parseCreateResult(body)
	case response.StatusCode >= 400 && response.StatusCode < 500:
		return CreateResult{}, ErrRejected
	default:
		return CreateResult{}, ErrUnavailable
	}
}

func parseCreateResult(body []byte) (CreateResult, error) {
	var decoded struct {
		Response struct {
			Payment struct {
				TokenID     string `json:"token_id"`
				URL         string `json:"url"`
				ExpiredDate string `json:"expired_date"`
			} `json:"payment"`
		} `json:"response"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return CreateResult{}, ErrInvalidResponse
	}
	payment := decoded.Response.Payment
	if strings.TrimSpace(payment.TokenID) == "" || strings.TrimSpace(payment.URL) == "" {
		return CreateResult{}, ErrInvalidResponse
	}
	result := CreateResult{TokenID: payment.TokenID, URL: payment.URL}
	if strings.TrimSpace(payment.ExpiredDate) != "" {
		if parsed, err := time.ParseInLocation("20060102150405", strings.TrimSpace(payment.ExpiredDate), timezone.GMT7); err == nil {
			result.ExpiredAt = &parsed
		}
	}
	return result, nil
}

func (d *DOKU) CheckStatus(ctx context.Context, orderCode string) (CheckStatusResult, error) {
	if !d.Configured() {
		return CheckStatusResult{}, ErrNotConfigured
	}
	requestID, err := d.generateRequestID()
	if err != nil {
		return CheckStatusResult{}, ErrUnavailable
	}
	target := dokuStatusTargetBase + url.PathEscape(orderCode)
	timestamp := d.now().UTC().Format(requestTimestampLayout)
	signature := signRequest(d.secretKey, d.clientID, requestID, timestamp, target, nil, false)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+target, nil)
	if err != nil {
		return CheckStatusResult{}, ErrUnavailable
	}
	request.Header.Set("Client-Id", d.clientID)
	request.Header.Set("Request-Id", requestID)
	request.Header.Set("Request-Timestamp", timestamp)
	request.Header.Set("Signature", signature)

	response, err := d.client.Do(request)
	if err != nil {
		return CheckStatusResult{}, ErrUnavailable
	}
	defer response.Body.Close()
	body, err := readLimited(response.Body)
	if err != nil {
		return CheckStatusResult{}, ErrUnavailable
	}
	if response.StatusCode == http.StatusNotFound {
		return CheckStatusResult{NotFound: true}, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode >= 400 && response.StatusCode < 500 {
			return CheckStatusResult{}, ErrRejected
		}
		return CheckStatusResult{}, ErrUnavailable
	}
	var decoded struct {
		Order struct {
			Amount json.RawMessage `json:"amount"`
			Status string          `json:"status"`
		} `json:"order"`
		Transaction struct {
			Status string `json:"status"`
		} `json:"transaction"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return CheckStatusResult{}, ErrInvalidResponse
	}
	status := strings.TrimSpace(decoded.Transaction.Status)
	if status == "" {
		status = strings.TrimSpace(decoded.Order.Status)
	}
	result := CheckStatusResult{Status: status}
	if amount, ok := ParseAmountRaw(decoded.Order.Amount); ok {
		result.Amount = amount
	}
	return result, nil
}

func (d *DOKU) VerifyWebhookSignature(clientID, requestID, timestamp, signature string, rawBody []byte) bool {
	if d == nil || !d.Configured() {
		return false
	}
	if clientID == "" || requestID == "" || timestamp == "" || signature == "" {
		return false
	}
	if !hmac.Equal([]byte(clientID), []byte(d.clientID)) {
		return false
	}
	expected := signRequest(d.secretKey, d.clientID, requestID, timestamp, dokuWebhookTarget, rawBody, true)
	return hmac.Equal([]byte(expected), []byte(signature))
}

func signRequest(secretKey, clientID, requestID, timestamp, target string, rawBody []byte, includeDigest bool) string {
	components := "Client-Id:" + clientID + "\n" +
		"Request-Id:" + requestID + "\n" +
		"Request-Timestamp:" + timestamp + "\n" +
		"Request-Target:" + target
	if includeDigest {
		sum := sha256.Sum256(rawBody)
		digest := base64.StdEncoding.EncodeToString(sum[:])
		components += "\nDigest:" + digest
	}
	mac := hmac.New(sha256.New, []byte(secretKey))
	_, _ = mac.Write([]byte(components))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func readLimited(reader io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, maxDOKUResponseBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxDOKUResponseBody {
		return nil, ErrInvalidResponse
	}
	return body, nil
}

// ParseAmountRaw parses DOKU inbound amounts tolerantly: JSON numbers and
// strings, including decimal forms such as "20000.00".
func ParseAmountRaw(raw json.RawMessage) (*big.Rat, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, false
	}
	if trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return nil, false
		}
		return ParseAmountText(text)
	}
	return ParseAmountText(string(trimmed))
}

// ParseAmountText parses a plain decimal number (optional sign and exponent)
// into an exact rational so amount comparisons have no float rounding drift.
func ParseAmountText(text string) (*big.Rat, bool) {
	value := strings.TrimSpace(text)
	if value == "" {
		return nil, false
	}
	negative := false
	switch value[0] {
	case '+':
		value = value[1:]
	case '-':
		negative = true
		value = value[1:]
	}
	if value == "" {
		return nil, false
	}
	exponent := 0
	if idx := strings.IndexAny(value, "eE"); idx >= 0 {
		mantissa := value[:idx]
		expText := value[idx+1:]
		if expText == "" {
			return nil, false
		}
		expNegative := false
		if expText[0] == '+' || expText[0] == '-' {
			expNegative = expText[0] == '-'
			expText = expText[1:]
		}
		if expText == "" {
			return nil, false
		}
		for i := 0; i < len(expText); i++ {
			if expText[i] < '0' || expText[i] > '9' {
				return nil, false
			}
		}
		parsed, err := strconv.Atoi(expText)
		if err != nil || parsed > 1000 {
			return nil, false
		}
		if expNegative {
			parsed = -parsed
		}
		exponent = parsed
		value = mantissa
	}
	digits := make([]byte, 0, len(value))
	fractionDigits := 0
	seenDot := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch == '.' {
			if seenDot {
				return nil, false
			}
			seenDot = true
			continue
		}
		if ch < '0' || ch > '9' {
			return nil, false
		}
		digits = append(digits, ch)
		if seenDot {
			fractionDigits++
		}
	}
	if len(digits) == 0 {
		return nil, false
	}
	numerator, ok := new(big.Int).SetString(string(digits), 10)
	if !ok {
		return nil, false
	}
	if negative {
		numerator.Neg(numerator)
	}
	scale := exponent - fractionDigits
	if scale > 1000 || scale < -1000 {
		return nil, false
	}
	ten := big.NewInt(10)
	if scale >= 0 {
		numerator.Mul(numerator, new(big.Int).Exp(ten, big.NewInt(int64(scale)), nil))
		return new(big.Rat).SetInt(numerator), true
	}
	denominator := new(big.Int).Exp(ten, big.NewInt(int64(-scale)), nil)
	return new(big.Rat).SetFrac(numerator, denominator), true
}
