package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestForwardToNoAlibi(t *testing.T) {
	const payload = `{"update_id":42,"callback_query":{"id":"cb-1"}}`
	const secret = "shared-test-secret"
	received := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = true
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("X-NO-ALIBI-Webhook-Secret"); got != secret {
			t.Errorf("secret header = %q, want %q", got, secret)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if string(body) != payload {
			t.Errorf("payload = %q, want %q", body, payload)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	app := &App{noalibiURL: server.URL, noalibiSecret: secret}
	if err := app.forwardToNoAlibi(context.Background(), []byte(payload)); err != nil {
		t.Fatalf("forwardToNoAlibi returned error: %v", err)
	}
	if !received {
		t.Fatal("NO ALIBI endpoint did not receive the update")
	}
}

func TestForwardToNoAlibiRejectsNon2xx(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	app := &App{noalibiURL: server.URL, noalibiSecret: "secret"}
	err := app.forwardToNoAlibi(context.Background(), []byte(strings.TrimSpace(`{"update_id":1}`)))
	if err == nil {
		t.Fatal("expected non-2xx response to be returned as an error")
	}
}
