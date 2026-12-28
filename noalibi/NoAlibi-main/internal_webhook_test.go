package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInternalWebhookRequiresSecret(t *testing.T) {
	h := &InternalWebhookServer{secret: "expected"}
	req := httptest.NewRequest(http.MethodPost, "/internal/telegram/update", strings.NewReader(`{"update_id":1}`))
	rec := httptest.NewRecorder()
	h.handle(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestInternalWebhookRejectsNonPost(t *testing.T) {
	h := &InternalWebhookServer{secret: "expected"}
	req := httptest.NewRequest(http.MethodGet, "/internal/telegram/update", nil)
	req.Header.Set("X-NO-ALIBI-Webhook-Secret", "expected")
	rec := httptest.NewRecorder()
	h.handle(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}
