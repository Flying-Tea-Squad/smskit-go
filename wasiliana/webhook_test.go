package wasiliana

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

func TestParseDeliveryReportFixtures(t *testing.T) {
	tests := []struct {
		name           string
		fixture        string
		wantErr        bool
		wantErrIs      error
		wantCorrelator string
		wantPhones     []string
		wantStatus     smskit.MessageStatus
		wantProvStatus string
		wantFailure    string
	}{
		{
			name:           "sent",
			fixture:        "dlr_sent.json",
			wantCorrelator: "message_test_100",
			wantPhones:     []string{"254700000000"},
			wantStatus:     smskit.StatusSent,
			wantProvStatus: "0",
			wantFailure:    "",
		},
		{
			name:           "delivered",
			fixture:        "dlr_delivered.json",
			wantCorrelator: "message_test_123",
			wantPhones:     []string{"254700000000"},
			wantStatus:     smskit.StatusDelivered,
			wantProvStatus: "1",
		},
		{
			name:           "failed",
			fixture:        "dlr_failed.json",
			wantCorrelator: "message_test_456",
			wantPhones:     []string{"254700000001"},
			wantStatus:     smskit.StatusFailed,
			wantProvStatus: "2",
			wantFailure:    "AbsentSubscriber",
		},
		{
			name:           "unknown status",
			fixture:        "dlr_unknown.json",
			wantCorrelator: "message_test_789",
			wantPhones:     []string{"254700000002"},
			wantStatus:     smskit.StatusUnknown,
			wantProvStatus: "99",
		},
		{
			name:    "malformed json",
			fixture: "dlr_malformed.json",
			wantErr: true,
		},
		{
			name:      "empty body",
			fixture:   "dlr_empty.json",
			wantErr:   true,
			wantErrIs: smskit.ErrInvalidRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body, err := os.ReadFile("testdata/" + tc.fixture)
			if err != nil {
				t.Fatal(err)
			}

			rep, err := ParseDeliveryReport(body)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseDeliveryReport() error = nil, want error")
				}
				if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
					t.Fatalf("errors.Is(%v, %v) = false", err, tc.wantErrIs)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDeliveryReport() unexpected error: %v", err)
			}
			if rep.Correlator != tc.wantCorrelator {
				t.Errorf("Correlator = %q, want %q", rep.Correlator, tc.wantCorrelator)
			}
			if !reflect.DeepEqual(rep.Phones, tc.wantPhones) {
				t.Errorf("Phones = %#v, want %#v", rep.Phones, tc.wantPhones)
			}
			if rep.Status != tc.wantStatus {
				t.Errorf("Status = %q, want %q", rep.Status, tc.wantStatus)
			}
			if rep.ProviderStatus != tc.wantProvStatus {
				t.Errorf("ProviderStatus = %q, want %q", rep.ProviderStatus, tc.wantProvStatus)
			}
			if rep.FailureReason != tc.wantFailure {
				t.Errorf("FailureReason = %q, want %q", rep.FailureReason, tc.wantFailure)
			}
			if !bytes.Equal(rep.Raw, body) {
				t.Errorf("Raw = %q, want %q", rep.Raw, body)
			}
		})
	}
}

func TestParseDeliveryReportEdgeCases(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		wantErr        bool
		wantStatus     smskit.MessageStatus
		wantProvStatus string
	}{
		{
			name:           "numeric sent",
			body:           `{"phone":["254700000000"],"correlator":"c1","deliveryStatus":0}`,
			wantStatus:     smskit.StatusSent,
			wantProvStatus: "0",
		},
		{
			name:           "numeric delivered",
			body:           `{"phone":["254700000000"],"correlator":"c2","deliveryStatus":1}`,
			wantStatus:     smskit.StatusDelivered,
			wantProvStatus: "1",
		},
		{
			name:           "numeric failed",
			body:           `{"phone":["254700000000"],"correlator":"c3","deliveryStatus":2}`,
			wantStatus:     smskit.StatusFailed,
			wantProvStatus: "2",
		},
		{
			name:           "numeric unknown",
			body:           `{"phone":["254700000000"],"correlator":"c4","deliveryStatus":42}`,
			wantStatus:     smskit.StatusUnknown,
			wantProvStatus: "42",
		},
		{
			name:           "missing deliveryStatus",
			body:           `{"phone":["254700000000"],"correlator":"c5"}`,
			wantStatus:     smskit.StatusUnknown,
			wantProvStatus: "",
		},
		{
			name:    "whitespace only",
			body:    "   \n\t ",
			wantErr: true,
		},
		{
			name:    "null body",
			body:    "null",
			wantErr: true,
		},
		{
			name:    "invalid deliveryStatus type",
			body:    `{"phone":["254700000000"],"correlator":"c6","deliveryStatus":true}`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := ParseDeliveryReport([]byte(tc.body))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseDeliveryReport() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDeliveryReport() unexpected error: %v", err)
			}
			if rep.Status != tc.wantStatus {
				t.Errorf("Status = %q, want %q", rep.Status, tc.wantStatus)
			}
			if rep.ProviderStatus != tc.wantProvStatus {
				t.Errorf("ProviderStatus = %q, want %q", rep.ProviderStatus, tc.wantProvStatus)
			}
		})
	}
}

func TestParseDeliveryReportCopiesRaw(t *testing.T) {
	input := []byte(`{"phone":["254700000000"],"correlator":"c1","deliveryStatus":"1"}`)
	orig := append([]byte(nil), input...)

	rep, err := ParseDeliveryReport(input)
	if err != nil {
		t.Fatal(err)
	}
	input[0] = 'X'

	if !bytes.Equal(rep.Raw, orig) {
		t.Fatalf("rep.Raw mutated when caller modified input: got %q, want %q", rep.Raw, orig)
	}
}

func FuzzParseDeliveryReport(f *testing.F) {
	fixtures := []string{
		"dlr_sent.json",
		"dlr_delivered.json",
		"dlr_failed.json",
		"dlr_unknown.json",
		"dlr_malformed.json",
		"dlr_empty.json",
	}
	for _, name := range fixtures {
		if b, err := os.ReadFile("testdata/" + name); err == nil {
			f.Add(b)
		}
	}
	f.Add([]byte(`{"phone":["254700000000"],"correlator":"c1","deliveryStatus":1}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[]`))

	f.Fuzz(func(t *testing.T, body []byte) {
		rep, err := ParseDeliveryReport(body)
		if err != nil {
			return
		}
		if rep == nil {
			t.Fatal("nil DeliveryReport with nil error")
		}
		if rep.Status == "" {
			t.Fatal("empty Status with nil error")
		}
		if len(rep.Raw) != len(body) {
			t.Fatalf("Raw length = %d, want %d", len(rep.Raw), len(body))
		}
	})
}
