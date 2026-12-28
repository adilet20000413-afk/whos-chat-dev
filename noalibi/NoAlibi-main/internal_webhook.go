package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// InternalWebhookServer accepts updates forwarded by WHO'S CHAT's public webhook.
// It deliberately does not register a Telegram webhook or start long polling.
type InternalWebhookServer struct {
	bot            *bot.Bot
	store          *MessageStore
	access         *AccessControl
	mediaMaxBytes  int64
	webPublicURL   string
	webToken       string
	secret         string
	server         *http.Server
}

func NewInternalWebhookServer(
	b *bot.Bot,
	store *MessageStore,
	access *AccessControl,
	mediaMaxBytes int64,
	webPublicURL string,
	webToken string,
	secret string,
	addr string,
) *InternalWebhookServer {
	h := &InternalWebhookServer{
		bot: b, store: store, access: access, mediaMaxBytes: mediaMaxBytes,
		webPublicURL: webPublicURL, webToken: webToken, secret: strings.TrimSpace(secret),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"no-alibi-internal"}`))
	})
	mux.HandleFunc("/internal/telegram/update", h.handle)
	h.server = &http.Server{
		Addr: addr, Handler: mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second,
		WriteTimeout: 90 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	return h
}

func (h *InternalWebhookServer) Start() error {
	return h.server.ListenAndServe()
}

func (h *InternalWebhookServer) Shutdown(ctx context.Context) error {
	return h.server.Shutdown(ctx)
}

func (h *InternalWebhookServer) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.secret == "" || subtle.ConstantTimeCompare(
		[]byte(r.Header.Get("X-NO-ALIBI-Webhook-Secret")), []byte(h.secret),
	) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	defer r.Body.Close()
	var update models.Update
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		http.Error(w, "invalid update", http.StatusBadRequest)
		return
	}
	handleUpdate(r.Context(), h.bot, &update, h.store, h.access, h.mediaMaxBytes, h.webPublicURL, h.webToken)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}
