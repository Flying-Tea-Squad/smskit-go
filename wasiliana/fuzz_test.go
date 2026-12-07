package wasiliana

import (
	"errors"
	"testing"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

func FuzzParseSendResponse(f *testing.F) {
	f.Add(200, []byte(`{"status":"success","data":"Successfully Dispatched the sms to process"}`))
	f.Add(200, []byte(`{"status":"failed","data":"Wrong sender id sent"}`))
	f.Add(200, []byte(`{"status":"maybe"}`))
	f.Add(200, []byte(`{not json`))
	f.Add(200, []byte(``))
	f.Add(401, []byte(`{"message":"ApiKey must be present in the header","code":"401"}`))
	f.Add(422, []byte(`{"message":"App does not exist","code":422}`))
	f.Add(429, []byte(`{}`))
	f.Add(500, []byte(`oops`))

	f.Fuzz(func(t *testing.T, status int, body []byte) {
		res, err := parseSendResponse(status, body) // must never panic
		if err != nil {
			var pe *smskit.ProviderError
			if !errors.As(err, &pe) {
				t.Fatalf("unexpected non-ProviderError: %T", err)
			}
		} else if res == nil {
			t.Fatal("nil result with nil error")
		}
	})
}

func FuzzToError(f *testing.F) {
	f.Add(400, []byte(`{}`))
	f.Add(401, []byte(`{"message":"App does not match your api key ","code":401}`))
	f.Add(422, []byte(`{"message":"App does not exist","code":422}`))
	f.Add(429, []byte(`{"status":"failed","data":"rate limit"}`))
	f.Add(500, []byte(`internal error`))
	f.Add(503, []byte(``))
	f.Add(200, []byte(`{"status":"failed","data":"sensitive +254700000000 body"}`))

	f.Fuzz(func(t *testing.T, status int, body []byte) {
		err := toError(status, body) // must never panic
		if err == nil {
			t.Fatal("toError returned nil")
		}
		var pe *smskit.ProviderError
		if !errors.As(err, &pe) {
			t.Fatalf("unexpected error type: %T", err)
		}
	})
}
