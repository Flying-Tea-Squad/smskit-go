package wasiliana

import (
	"context"
	"net/http"
	"testing"
)

func BenchmarkParseSendResponse(b *testing.B) {
	body := []byte(fixture(b, "send_success.json"))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseSendResponse(http.StatusOK, body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkToError(b *testing.B) {
	body := []byte(fixture(b, "send_failed_sender_id.json"))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = toError(http.StatusOK, body)
	}
}

func BenchmarkSendSMS(b *testing.B) {
	successBody := []byte(fixture(b, "send_success.json"))
	c, _ := newClient(b, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(successBody)
	}, nil)
	m := msg()
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.SendSMS(ctx, m); err != nil {
			b.Fatal(err)
		}
	}
}
