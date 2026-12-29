package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
	"testing"
)

func TestDispatchSkipsWhoSChatConsentCommands(t *testing.T) {
	app := &App{}
	for _, text := range []string{"/share", "/share@mybot", "/stop_share", "/stop_share@mybot"} {
		err := app.dispatchToNoAlibi(context.Background(), []byte(`{}`), Update{Message: &TGMessage{Text: text}})
		if err != nil { t.Fatalf("%s should be handled only by WHO'S CHAT: %v", text, err) }
	}
}

func TestDispatchRequiresEmbeddedEngineForOtherUpdates(t *testing.T) {
	app := &App{}
	err := app.dispatchToNoAlibi(context.Background(), []byte(`{"update_id":1}`), Update{})
	if err == nil { t.Fatal("expected missing embedded engine error") }
}

func TestRegisterTelegramWebhookRequiresHTTPS(t *testing.T) {
	if err := registerTelegramWebhook("token", "http://example.com/telegram/webhook", "secret"); err == nil {
		t.Fatal("expected HTTP webhook URL to be rejected")
	}
}

func TestValidTelegramInitDataSignature(t *testing.T) {
	const token = "123456:unit-test-token"
	values := url.Values{
		"auth_date": {"1800000000"},
		"query_id":  {"AAEAAAE"},
		"user":      {`{"id":123456,"first_name":"Test"}`},
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values.Get(key))
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	_, _ = mac.Write([]byte(strings.Join(parts, "\n")))
	values.Set("hash", hex.EncodeToString(mac.Sum(nil)))

	if !validTelegramInitDataSignature(values, token) {
		t.Fatal("valid Telegram initData signature was rejected")
	}

	values.Set("user", `{"id":999999,"first_name":"Tampered"}`)
	if validTelegramInitDataSignature(values, token) {
		t.Fatal("tampered Telegram initData was accepted")
	}
}

func TestValidTelegramInitDataSignatureRejectsMissingHash(t *testing.T) {
	if validTelegramInitDataSignature(url.Values{"auth_date": {"1800000000"}}, "token") {
		t.Fatal("initData without a hash must be rejected")
	}
}
