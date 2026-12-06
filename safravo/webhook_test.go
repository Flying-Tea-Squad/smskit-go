package safravo

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

func signPayload(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignature(t *testing.T) {
	secret := []byte("whsec_0123456789abcdef0123456789abcdef")
	body := fixture(t, "webhook_delivery.json")
	validSig := signPayload(secret, body)

	if err := VerifySignature(secret, body, validSig); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}

	tampered := append([]byte(nil), body...)
	tampered[0] = ' '

	cases := []struct {
		name   string
		secret []byte
		body   []byte
		sig    string
	}{
		{"body changed by one byte", secret, tampered, validSig},
		{"wrong secret", []byte("whsec_wrong"), body, validSig},
		{"empty secret", nil, body, validSig},
		{"missing signature", secret, body, ""},
		{"missing sha256 prefix", secret, body, validSig[len("sha256="):]},
		{"non-hex signature", secret, body, "sha256=not-valid-hex"},
		{"short hex signature", secret, body, "sha256=deadbeef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := VerifySignature(tc.secret, tc.body, tc.sig); !errors.Is(err, ErrInvalidSignature) {
				t.Fatalf("err = %v, want ErrInvalidSignature", err)
			}
		})
	}
}

func TestVerifyRequest(t *testing.T) {
	secret := []byte("whsec_test_secret")
	body := fixture(t, "webhook_inbound.json")

	req := httptest.NewRequest(http.MethodPost, "/webhooks/safravo", bytes.NewReader(body))
	req.Header.Set(SignatureHeader, signPayload(secret, body))

	got, err := VerifyRequest(secret, req)
	if err != nil {
		t.Fatalf("VerifyRequest failed: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("returned body mismatch")
	}

	badReq := httptest.NewRequest(http.MethodPost, "/webhooks/safravo", bytes.NewReader(body))
	badReq.Header.Set(SignatureHeader, "sha256=0000")
	if _, err := VerifyRequest(secret, badReq); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("err = %v, want ErrInvalidSignature", err)
	}
}

func TestParseDeliveryReport(t *testing.T) {
	rep, err := ParseDeliveryReport(fixture(t, "webhook_delivery.json"))
	if err != nil {
		t.Fatal(err)
	}
	if rep.EventID != "evt_01HTXYZ124" ||
		rep.Event != "message.status_updated" ||
		rep.MessageID != "6634e2b1a7c3f500231a8b01" ||
		rep.Status != smskit.StatusDelivered ||
		rep.ProviderStatus != "delivered" ||
		len(rep.Raw) == 0 {
		t.Errorf("report = %+v", rep)
	}

	unknownPayload := []byte(`{"id":"evt_2","event":"message.status_updated","data":{"message_id":"m1","status":"carrier_queued_weird"}}`)
	unknownRep, err := ParseDeliveryReport(unknownPayload)
	if err != nil {
		t.Fatal(err)
	}
	if unknownRep.Status != smskit.StatusUnknown || unknownRep.ProviderStatus != "carrier_queued_weird" {
		t.Errorf("unknown status = %+v", unknownRep)
	}

	for _, bad := range [][]byte{
		[]byte(`{bad json`),
		[]byte(`{"event":"message.created","data":{"message_id":"m1"}}`),
		[]byte(`{"event":"message.status_updated","data":{"status":"delivered"}}`),
	} {
		if _, err := ParseDeliveryReport(bad); err == nil {
			t.Errorf("expected error for %s", bad)
		}
	}
}

func TestParseInboundMessage(t *testing.T) {
	msg, err := ParseInboundMessage(fixture(t, "webhook_inbound.json"))
	if err != nil {
		t.Fatal(err)
	}
	if msg.EventID != "evt_01HTXYZ123" ||
		msg.MessageID != "6634e2b1a7c3f500231a8b01" ||
		msg.ConversationID != "6634e2b1a7c3f500231a8b02" ||
		msg.Channel != "sms" ||
		msg.Direction != "inbound" ||
		msg.Text != "Hello, I need help with my order." ||
		msg.From != "+254700000000" ||
		msg.ContactName != "Test User" ||
		len(msg.Raw) == 0 {
		t.Errorf("inbound = %+v", msg)
	}

	for _, bad := range [][]byte{
		[]byte(`{bad json`),
		[]byte(`{"event":"message.status_updated","data":{"message_id":"m1"}}`),
		[]byte(`{"event":"message.created","data":{"message_id":"m1","direction":"outbound"}}`),
		[]byte(`{"event":"message.created","data":{"direction":"inbound"}}`),
	} {
		if _, err := ParseInboundMessage(bad); err == nil {
			t.Errorf("expected error for %s", bad)
		}
	}
}
