package main

import (
	"context"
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
