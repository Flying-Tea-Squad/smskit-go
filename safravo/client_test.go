package safravo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

const (
	testKey       = "secret-key-123"
	testPartnerID = "17042"
	testSenderID  = "SAFRAVO"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newClient(t *testing.T, h http.HandlerFunc, mut func(*Config)) (*Client, *int32) {
	t.Helper()
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	cfg := Config{
		APIKey:    testKey,
		PartnerID: testPartnerID,
		BaseURL:   srv.URL,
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
		To:   "254700000000",
		From: testSenderID,
		Body: "hello",
	}
}

func TestNewValidation(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{"empty config", Config{}},
		{"missing api key", Config{PartnerID: testPartnerID}},
		{"whitespace api key", Config{APIKey: "   ", PartnerID: testPartnerID}},
		{"missing partner id", Config{APIKey: testKey}},
		{"whitespace partner id", Config{APIKey: testKey, PartnerID: "  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.cfg); !errors.Is(err, smskit.ErrInvalidRequest) {
				t.Fatalf("err = %v, want ErrInvalidRequest", err)
			}
		})
	}
}

func TestNewDoesNotModifyHTTPClient(t *testing.T) {
	hc := &http.Client{Timeout: 7 * time.Second}
	if _, err := New(Config{APIKey: testKey, PartnerID: testPartnerID, HTTPClient: hc}); err != nil {
		t.Fatal(err)
	}
	if hc.Timeout != 7*time.Second || hc.Transport != nil {
		t.Errorf("caller client modified: %+v", hc)
	}
}

func TestSendSuccessContract(t *testing.T) {
	var raw map[string]any
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/sms/v1/messages" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type = %q", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("accept = %q", r.Header.Get("Accept"))
		}
		if r.Header.Get("User-Agent") != "test-agent" {
			t.Errorf("user agent = %q", r.Header.Get("User-Agent"))
		}
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(fixture(t, "send_success.json"))
	}, func(c *Config) { c.UserAgent = "test-agent" })

	res, err := c.SendSMS(context.Background(), sampleMsg())
	if err != nil {
		t.Fatal(err)
	}
	if raw["apikey"] != testKey || raw["partnerID"] != testPartnerID ||
		raw["mobile"] != "254700000000" || raw["message"] != "hello" ||
		raw["shortcode"] != testSenderID {
		t.Errorf("request body = %#v", raw)
	}
	if res.MessageID != "6a75f98e6a7ffaa197c19424" ||
		res.Status != smskit.StatusSent ||
		res.Provider != "safravo" ||
		res.ProviderStatus != "sent" ||
		len(res.Raw) == 0 {
		t.Errorf("result = %+v", res)
	}
}

func TestSendUsesConfigSenderIDFallback(t *testing.T) {
	var raw map[string]any
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&raw)
		_, _ = w.Write(fixture(t, "send_success.json"))
	}, func(c *Config) { c.SenderID = "DEFAULT-ID" })

	_, err := c.SendSMS(context.Background(), smskit.SMSMessage{To: "254700000000", Body: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if raw["shortcode"] != "DEFAULT-ID" {
		t.Errorf("shortcode = %#v, want DEFAULT-ID", raw["shortcode"])
	}
}

func TestSendUnknownStatusMapsToStatusUnknown(t *testing.T) {
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"msg-1","status":"carrier_pending"}`))
	}, nil)

	res, err := c.SendSMS(context.Background(), sampleMsg())
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != smskit.StatusUnknown || res.ProviderStatus != "carrier_pending" {
		t.Errorf("result = %+v", res)
	}
}

func TestSendErrors(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		kind      smskit.ErrorKind
		retryable bool
		code      string
		message   string
	}{
		{"401 fixture", 401, "error_401.json", smskit.ErrorAuthentication, false, "SMS_PROVIDER_AUTHENTICATION_FAILED", "invalid credentials"},
		{"provider 1001 invalid sender", 400, `{"statusCode":400,"providerCode":1001,"message":"bad sender 254700000000"}`, smskit.ErrorInvalidRequest, false, "1001", "invalid sender id"},
		{"provider 1003 invalid mobile", 400, `{"statusCode":400,"providerCode":1003}`, smskit.ErrorInvalidRequest, false, "1003", "invalid mobile number"},
		{"provider 1004 insufficient credits", 402, `{"statusCode":402,"providerCode":1004}`, smskit.ErrorRejected, false, "1004", "insufficient credits"},
		{"provider 1005 system error", 500, `{"statusCode":500,"providerCode":1005}`, smskit.ErrorTemporary, true, "1005", "provider system error"},
		{"provider 4090 internal error", 500, `{"statusCode":500,"providerCode":4090}`, smskit.ErrorTemporary, true, "4090", "internal provider error"},
		{"provider 4091 partner missing", 400, `{"statusCode":400,"providerCode":4091}`, smskit.ErrorInvalidRequest, false, "4091", "partner id missing"},
		{"provider 4092 apikey missing", 401, `{"statusCode":401,"providerCode":4092}`, smskit.ErrorAuthentication, false, "4092", "api key missing"},
		{"403 forbidden", 403, `{"error":{"code":"forbidden","statusCode":403}}`, smskit.ErrorAuthorization, false, "forbidden", ""},
		{"422 rejected", 422, `{"error":{"code":"channel_unavailable","statusCode":422}}`, smskit.ErrorRejected, false, "channel_unavailable", ""},
		{"429 rate limited", 429, "error_rate_limit.json", smskit.ErrorRateLimited, true, "rate_limit_exceeded", ""},
		{"502 bad gateway", 502, `oops`, smskit.ErrorTemporary, true, "", ""},
		{"503 unavailable", 503, ``, smskit.ErrorTemporary, true, "", ""},
		{"200 failed status", 200, `{"id":"msg-1","status":"failed"}`, smskit.ErrorRejected, false, "", ""},
		{"malformed json", 200, `{not json`, smskit.ErrorProvider, false, "", "malformed response"},
		{"empty body", 200, ``, smskit.ErrorProvider, false, "", "malformed response"},
		{"missing id and status", 200, `{}`, smskit.ErrorProvider, false, "", "malformed response"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.body)
			if strings.HasSuffix(tc.body, ".json") {
				body = fixture(t, tc.body)
			}
			c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write(body)
			}, nil)
			res, err := c.SendSMS(context.Background(), sampleMsg())
			var pe *smskit.ProviderError
			if res != nil || !errors.As(err, &pe) {
				t.Fatalf("res=%v err=%v", res, err)
			}
			if pe.Kind != tc.kind || pe.Retryable != tc.retryable || pe.Provider != "safravo" || pe.HTTPStatus != tc.status {
				t.Errorf("got kind=%s retry=%v http=%d, want kind=%s retry=%v http=%d",
					pe.Kind, pe.Retryable, pe.HTTPStatus, tc.kind, tc.retryable, tc.status)
			}
			if tc.code != "" && pe.Code != tc.code {
				t.Errorf("code = %q, want %q", pe.Code, tc.code)
			}
			if tc.message != "" && pe.Message != tc.message {
				t.Errorf("message = %q, want %q", pe.Message, tc.message)
			}
			for _, secret := range []string{testKey, testPartnerID, "254700000000", "hello"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error leaks %q: %v", secret, err)
				}
			}
		})
	}
}

func TestInvalidInputMakesNoRequest(t *testing.T) {
	c, n := newClient(t, func(w http.ResponseWriter, r *http.Request) {}, nil)
	for _, m := range []smskit.SMSMessage{
		{From: testSenderID, Body: "b"},
		{To: "254700000000", From: testSenderID},
		{To: "254700000000", Body: "b"},
	} {
		if _, err := c.SendSMS(context.Background(), m); !errors.Is(err, smskit.ErrInvalidRequest) {
			t.Errorf("%+v: err = %v", m, err)
		}
	}
	if atomic.LoadInt32(n) != 0 {
		t.Errorf("%d requests sent", *n)
	}
}

func TestCancelledContext(t *testing.T) {
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.SendSMS(ctx, sampleMsg())
	var pe *smskit.ProviderError
	if !errors.As(err, &pe) || pe.Kind != smskit.ErrorTransport || pe.Retryable {
		t.Fatalf("err = %v", err)
	}
}

func TestTimeoutNotRetried(t *testing.T) {
	c, n := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}, func(c *Config) { c.HTTPClient = &http.Client{Timeout: 50 * time.Millisecond} })
	_, err := c.SendSMS(context.Background(), sampleMsg())
	var pe *smskit.ProviderError
	if !errors.As(err, &pe) || pe.Kind != smskit.ErrorTransport || pe.Retryable {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), testPartnerID) {
		t.Errorf("error leaks credentials: %v", err)
	}
	if got := atomic.LoadInt32(n); got != 1 {
		t.Errorf("requests = %d, want exactly 1 (no retry)", got)
	}
}
