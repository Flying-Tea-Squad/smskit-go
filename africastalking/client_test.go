package africastalking

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
	"github.com/Flying-Tea-Squad/smskit-go/internal/testutil"
)

const (
	testUsername = "sandbox"
	testAPIKey   = "secret-at-key-123"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newTestClient(t *testing.T, h http.HandlerFunc, mut func(*Config)) (*Client, *int32) {
	t.Helper()
	var n int32
	srv, _ := testutil.Server(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	cfg := Config{
		Username: testUsername,
		APIKey:   testAPIKey,
		BaseURL:  srv.URL,
	}
	if mut != nil {
		mut(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c, &n
}

func sampleMsg() smskit.SMSMessage {
	return smskit.SMSMessage{
		To:   "+254711000000",
		From: "SMSKIT",
		Body: "hello from test",
	}
}

func TestNewValidationAndDefaults(t *testing.T) {
	for _, cfg := range []Config{
		{},
		{Username: "sandbox"},
		{APIKey: testAPIKey},
		{Username: "   ", APIKey: testAPIKey},
		{Username: "sandbox", APIKey: "   "},
	} {
		if _, err := New(cfg); !errors.Is(err, smskit.ErrInvalidRequest) {
			t.Errorf("New(%+v) err = %v, want ErrInvalidRequest", cfg, err)
		}
	}

	prod, err := New(Config{Username: "app", APIKey: testAPIKey})
	if err != nil {
		t.Fatal(err)
	}
	if prod.baseURL != productionBaseURL {
		t.Errorf("prod baseURL = %q, want %q", prod.baseURL, productionBaseURL)
	}

	sb, err := New(Config{Username: "sandbox", APIKey: testAPIKey, Sandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	if sb.baseURL != sandboxBaseURL {
		t.Errorf("sandbox baseURL = %q, want %q", sb.baseURL, sandboxBaseURL)
	}
}

func TestNewDoesNotModifyHTTPClient(t *testing.T) {
	hc := &http.Client{Timeout: 7 * time.Second}
	if _, err := New(Config{Username: testUsername, APIKey: testAPIKey, HTTPClient: hc}); err != nil {
		t.Fatal(err)
	}
	if hc.Timeout != 7*time.Second || hc.Transport != nil {
		t.Errorf("caller HTTPClient modified: %+v", hc)
	}
}

func TestSendSMSContract(t *testing.T) {
	var gotForm url.Values
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/version1/messaging" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("apiKey") != testAPIKey {
			t.Errorf("apiKey header = %q", r.Header.Get("apiKey"))
		}
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if r.Header.Get("User-Agent") != "smskit-test/1.0" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		gotForm, err = url.ParseQuery(string(rawBody))
		if err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(fixture(t, "send_success.json")))
	}, func(cfg *Config) {
		cfg.UserAgent = "smskit-test/1.0"
	})

	res, err := c.SendSMS(context.Background(), sampleMsg())
	if err != nil {
		t.Fatal(err)
	}
	if gotForm.Get("username") != testUsername ||
		gotForm.Get("to") != "+254711000000" ||
		gotForm.Get("from") != "SMSKIT" ||
		gotForm.Get("message") != "hello from test" {
		t.Errorf("form = %v", gotForm)
	}
	if res.MessageID != "ATXid_1234567890abcdef" ||
		res.Status != smskit.StatusSent ||
		res.Provider != "africastalking" ||
		res.ProviderStatus != "Success" ||
		len(res.Raw) == 0 {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestSendSMSOmitsEmptyFromAndNormalizesStatuses(t *testing.T) {
	cases := []struct {
		name           string
		body           string
		wantStatus     smskit.MessageStatus
		wantProvStatus string
	}{
		{
			name:           "100 processed",
			body:           `{"SMSMessageData":{"Message":"Sent","Recipients":[{"statusCode":100,"number":"+254711000000","status":"Processed","messageId":"ATXid_100"}]}}`,
			wantStatus:     smskit.StatusAccepted,
			wantProvStatus: "Processed",
		},
		{
			name:           "102 queued",
			body:           fixture(t, "send_queued.json"),
			wantStatus:     smskit.StatusQueued,
			wantProvStatus: "Queued",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hasFrom bool
			c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				rawBody, _ := io.ReadAll(r.Body)
				q, _ := url.ParseQuery(string(rawBody))
				_, hasFrom = q["from"]
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(tc.body))
			}, nil)
			res, err := c.SendSMS(context.Background(), smskit.SMSMessage{
				To:   "+254711000000",
				Body: "hello",
			})
			if err != nil {
				t.Fatal(err)
			}
			if hasFrom {
				t.Errorf("expected empty From to be omitted from form")
			}
			if res.Status != tc.wantStatus || res.ProviderStatus != tc.wantProvStatus {
				t.Errorf("got status=%q providerStatus=%q, want %q/%q", res.Status, res.ProviderStatus, tc.wantStatus, tc.wantProvStatus)
			}
		})
	}
}

func TestSendSMSErrorsAndRedaction(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		kind      smskit.ErrorKind
		retryable bool
		code      string
		message   string
	}{
		{"400 bad request", 400, `{"message":"bad"}`, smskit.ErrorInvalidRequest, false, "", ""},
		{"401 unauthorized", 401, fixture(t, "error_401.json"), smskit.ErrorAuthentication, false, "", ""},
		{"403 forbidden", 403, `{}`, smskit.ErrorAuthorization, false, "", ""},
		{"422 rejected", 422, `{}`, smskit.ErrorRejected, false, "", ""},
		{"429 rate limited", 429, `{}`, smskit.ErrorRateLimited, true, "", ""},
		{"500 server error", 500, `oops`, smskit.ErrorTemporary, true, "", ""},
		{"503 unavailable", 503, ``, smskit.ErrorTemporary, true, "", ""},
		{"malformed json", 201, `{not json`, smskit.ErrorProvider, false, "", "malformed response"},
		{"empty body", 201, ``, smskit.ErrorProvider, false, "", "malformed response"},
		{"recipient 401 risk hold", 201, `{"SMSMessageData":{"Message":"Sent to 0/1","Recipients":[{"statusCode":401,"number":"+254711000000","status":"RiskHold","messageId":"None"}]}}`, smskit.ErrorRejected, false, "401", "risk hold"},
		{"recipient 402 invalid sender", 201, `{"SMSMessageData":{"Message":"Sent to 0/1","Recipients":[{"statusCode":402,"number":"+254711000000","status":"InvalidSenderId","messageId":"None"}]}}`, smskit.ErrorInvalidRequest, false, "402", "invalid sender id"},
		{"recipient 403 invalid number", 201, fixture(t, "send_invalid_number.json"), smskit.ErrorInvalidRequest, false, "403", "invalid phone number"},
		{"recipient 405 insufficient balance", 201, `{"SMSMessageData":{"Message":"Sent to 0/1","Recipients":[{"statusCode":405,"number":"+254711000000","status":"InsufficientBalance","messageId":"None"}]}}`, smskit.ErrorRejected, false, "405", "insufficient balance"},
		{"recipient 406 blacklisted", 201, `{"SMSMessageData":{"Message":"Sent to 0/1","Recipients":[{"statusCode":406,"number":"+254711000000","status":"UserInBlackList","messageId":"None"}]}}`, smskit.ErrorRejected, false, "406", "recipient blacklisted"},
		{"recipient 502 gateway timeout", 201, `{"SMSMessageData":{"Message":"Sent to 0/1","Recipients":[{"statusCode":502,"number":"+254711000000","status":"GatewayTimeout","messageId":"None"}]}}`, smskit.ErrorTemporary, true, "502", "provider gateway error"},
		{"empty recipients known msg", 201, `{"SMSMessageData":{"Message":"InvalidSenderId","Recipients":[]}}`, smskit.ErrorInvalidRequest, false, "", "InvalidSenderId"},
		{"empty recipients unknown msg leaks nothing", 201, `{"SMSMessageData":{"Message":"Failed for +254711000000","Recipients":[]}}`, smskit.ErrorRejected, false, "", "no recipients accepted"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}, nil)

			res, err := c.SendSMS(context.Background(), sampleMsg())
			var pe *smskit.ProviderError
			if res != nil || !errors.As(err, &pe) {
				t.Fatalf("res=%v err=%v, want *ProviderError", res, err)
			}
			if pe.Provider != "africastalking" || pe.Kind != tc.kind || pe.Retryable != tc.retryable || pe.HTTPStatus != tc.status {
				t.Errorf("got provider=%q kind=%s retry=%v http=%d", pe.Provider, pe.Kind, pe.Retryable, pe.HTTPStatus)
			}
			if tc.code != "" && pe.Code != tc.code {
				t.Errorf("code = %q, want %q", pe.Code, tc.code)
			}
			if tc.message != "" && pe.Message != tc.message {
				t.Errorf("message = %q, want %q", pe.Message, tc.message)
			}
			for _, secret := range []string{testAPIKey, "+254711000000", "hello from test"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error leaks %q: %v", secret, err)
				}
			}
		})
	}
}

func TestInvalidInputMakesNoRequest(t *testing.T) {
	c, n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {}, nil)
	for _, m := range []smskit.SMSMessage{
		{From: "SMSKIT", Body: "hello"},
		{To: "+254711000000", From: "SMSKIT"},
	} {
		if _, err := c.SendSMS(context.Background(), m); !errors.Is(err, smskit.ErrInvalidRequest) {
			t.Errorf("%+v: err = %v, want ErrInvalidRequest", m, err)
		}
	}
	if got := atomic.LoadInt32(n); got != 0 {
		t.Errorf("%d requests sent, want 0", got)
	}
}

func TestCancelledContext(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.SendSMS(ctx, sampleMsg())
	var pe *smskit.ProviderError
	if !errors.As(err, &pe) || pe.Kind != smskit.ErrorTransport || pe.Retryable {
		t.Fatalf("err = %v, want non-retryable ErrorTransport", err)
	}
}

func TestTimeoutNotRetried(t *testing.T) {
	c, n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
	}, func(cfg *Config) {
		cfg.HTTPClient = &http.Client{Timeout: 50 * time.Millisecond}
	})
	_, err := c.SendSMS(context.Background(), sampleMsg())
	var pe *smskit.ProviderError
	if !errors.As(err, &pe) || pe.Kind != smskit.ErrorTransport || pe.Retryable {
		t.Fatalf("err = %v, want non-retryable ErrorTransport", err)
	}
	if strings.Contains(err.Error(), testAPIKey) {
		t.Errorf("error leaks apiKey: %v", err)
	}
	if got := atomic.LoadInt32(n); got != 1 {
		t.Errorf("requests = %d, want 1 (no retry)", got)
	}
}

func TestSendBulkSMSPartialFailure(t *testing.T) {
	var gotForm url.Values
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ := io.ReadAll(r.Body)
		gotForm, _ = url.ParseQuery(string(rawBody))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(fixture(t, "send_bulk_partial.json")))
	}, nil)

	mode := 1
	res, err := c.SendBulkSMS(context.Background(), BulkSMSMessage{
		To:          []string{"+254711000000", "+254700000000"},
		From:        "SMSKIT",
		Body:        "bulk hello",
		BulkSMSMode: &mode,
		Enqueue:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotForm.Get("to") != "+254711000000,+254700000000" ||
		gotForm.Get("bulkSMSMode") != "1" ||
		gotForm.Get("enqueue") != "1" {
		t.Errorf("bulk form = %v", gotForm)
	}
	if len(res.Recipients) != 2 {
		t.Fatalf("len(Recipients) = %d, want 2", len(res.Recipients))
	}
	if res.Recipients[0].Status != smskit.StatusSent || res.Recipients[0].Err != nil || res.Recipients[0].MessageID != "ATXid_bulk_001" {
		t.Errorf("recipient[0] = %+v", res.Recipients[0])
	}
	var pe *smskit.ProviderError
	if res.Recipients[1].Status != smskit.StatusFailed || !errors.As(res.Recipients[1].Err, &pe) || pe.Kind != smskit.ErrorInvalidRequest || pe.Code != "403" {
		t.Errorf("recipient[1] = %+v", res.Recipients[1])
	}
}

func TestBulkSMSValidationMakesNoRequest(t *testing.T) {
	c, n := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {}, nil)
	for _, m := range []BulkSMSMessage{
		{Body: "hi"},
		{To: []string{"+254711000000", ""}, Body: "hi"},
		{To: []string{"+254711000000"}},
	} {
		if _, err := c.SendBulkSMS(context.Background(), m); !errors.Is(err, smskit.ErrInvalidRequest) {
			t.Errorf("%+v: err = %v, want ErrInvalidRequest", m, err)
		}
	}
	if got := atomic.LoadInt32(n); got != 0 {
		t.Errorf("%d requests sent, want 0", got)
	}
}
