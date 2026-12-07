package smskit

import "testing"

func FuzzNormalizeStatus(f *testing.F) {
	seeds := []string{
		"",
		"accepted",
		"QUEUED",
		"  Sent  ",
		"delivered",
		"read",
		"failed",
		"pending",
		"unknown",
		"\t\n",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	mapping := map[string]MessageStatus{
		"accepted":  StatusAccepted,
		"queued":    StatusQueued,
		"sent":      StatusSent,
		"delivered": StatusDelivered,
		"read":      StatusRead,
		"failed":    StatusFailed,
		"pending":   "",
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got := NormalizeStatus(raw, mapping)
		if got == "" {
			t.Fatalf("NormalizeStatus(%q) returned empty status", raw)
		}
	})
}

func FuzzWhatsAppMediaValidate(f *testing.F) {
	f.Add("+254700000000", "https://example.com/image.png")
	f.Add("", "")
	f.Add("   ", "http://example.com")
	f.Add("+254700000000", "ftp://example.com/file")
	f.Add("+254700000000", "://bad-url")
	f.Fuzz(func(t *testing.T, to, rawURL string) {
		m := WhatsAppMedia{To: to, URL: rawURL}
		_ = m.Validate() // must never panic
	})
}

func FuzzWhatsAppTemplateValidate(f *testing.F) {
	f.Add("+254700000000", "otp", "en", "123456")
	f.Add("", "", "", "")
	f.Add("+254700000000", "otp", "en", "   ")
	f.Fuzz(func(t *testing.T, to, name, lang, param string) {
		m := WhatsAppTemplate{
			To:         to,
			Name:       name,
			Language:   lang,
			Parameters: []string{param},
		}
		_ = m.Validate() // must never panic
	})
}
