package smskit

import "testing"

func BenchmarkNormalizeStatus(b *testing.B) {
	mapping := map[string]MessageStatus{
		"accepted":  StatusAccepted,
		"queued":    StatusQueued,
		"sent":      StatusSent,
		"delivered": StatusDelivered,
		"read":      StatusRead,
		"failed":    StatusFailed,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = NormalizeStatus("  Queued ", mapping)
	}
}

func BenchmarkSMSMessageValidate(b *testing.B) {
	m := SMSMessage{To: "+254700000000", From: "sender", Body: "hello"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = m.Validate()
	}
}

func BenchmarkWhatsAppMediaValidate(b *testing.B) {
	m := WhatsAppMedia{To: "+254700000000", URL: "https://example.com/a.png"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = m.Validate()
	}
}
