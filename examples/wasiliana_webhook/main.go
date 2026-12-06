package main

import (
	"io"
	"log"
	"net/http"
	"os"

	"github.com/Flying-Tea-Squad/smskit-go/wasiliana"
)

const maxWebhookBodyBytes = 64 << 10 // 64 KiB

func main() {
	secretPath := os.Getenv("WEBHOOK_SECRET_PATH")
	if secretPath == "" {
		log.Fatal("WEBHOOK_SECRET_PATH must be set")
	}

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	// Wasiliana does not document a webhook signature. Mitigate spoofed
	// requests by serving on a secret URL path, allow-listing Wasiliana IPs
	// at your proxy/firewall if published, and verifying rep.Correlator
	// against message_uid values you sent.
	mux := http.NewServeMux()
	mux.HandleFunc("/wasiliana/dlr/"+secretPath, handleDeliveryReport)

	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func handleDeliveryReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes))
	if err != nil {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}

	rep, err := wasiliana.ParseDeliveryReport(body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// TODO(app): match rep.Correlator against sent messages and de-duplicate
	// before updating application state.
	// Never log rep.Phones or rep.Raw.
	log.Printf("delivery report correlator=%q status=%s provider_status=%q", rep.Correlator, rep.Status, rep.ProviderStatus)
	w.WriteHeader(http.StatusOK)
}
