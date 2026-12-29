package noalibi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Config struct {
	BotToken string
	AdminUserID string
	AdminUserIDs string
	DatabaseURL string
	DatabaseSchema string
	WebAddr string
	WebPublicURL string
	WebToken string
	MediaMaxMB int
	MediaBackfillBatch int
	MediaBackfillIntervalSec int
	MediaBackfillLookbackHours int
	PhotoRetentionDays int
}

type Engine struct {
	bot *bot.Bot
	store *MessageStore
	access *AccessControl
	web *WebServer
	mediaMaxBytes int64
	webPublicURL string
	webToken string
	cancel context.CancelFunc
}

func NewEngine(parent context.Context, cfg Config) (*Engine, error) {
	if strings.TrimSpace(cfg.BotToken) == "" {
		return nil, errors.New("NO ALIBI requires the shared BOT_TOKEN")
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return nil, errors.New("NOALIBI_DATABASE_URL is required")
	}
	if !validWebUIToken(cfg.WebToken) {
		return nil, errors.New("WEB_UI_TOKEN must be a random secret of at least 32 characters; replace the example value")
	}
	adminID, err := strconv.ParseInt(strings.TrimSpace(cfg.AdminUserID), 10, 64)
	if err != nil || adminID <= 0 {
		return nil, errors.New("YOUR_USER_ID or ADMIN_TELEGRAM_ID must be a positive Telegram user ID")
	}
	if cfg.MediaMaxMB <= 0 { cfg.MediaMaxMB = 50 }
	if cfg.MediaBackfillBatch <= 0 { cfg.MediaBackfillBatch = 40 }
	if cfg.MediaBackfillIntervalSec <= 0 { cfg.MediaBackfillIntervalSec = 30 }
	if cfg.MediaBackfillLookbackHours <= 0 { cfg.MediaBackfillLookbackHours = 24 }
	if cfg.PhotoRetentionDays <= 0 { cfg.PhotoRetentionDays = 30 }
	if strings.TrimSpace(cfg.WebAddr) == "" { cfg.WebAddr = ":8090" }

	InitBotStyleFromEnv()
	store, err := NewMessageStore(parent, cfg.DatabaseURL, cfg.DatabaseSchema)
	if err != nil { return nil, fmt.Errorf("initialize NO ALIBI database: %w", err) }
	b, err := bot.New(cfg.BotToken, bot.WithHTTPClient(60*time.Second, &http.Client{Timeout: 75*time.Second}))
	if err != nil { store.Close(); return nil, fmt.Errorf("initialize shared Telegram bot client: %w", err) }
	access := NewAccessControl(adminID, cfg.AdminUserIDs)
	if _, err := b.SetMyCommands(parent, &bot.SetMyCommandsParams{Commands: []models.BotCommand{
		{Command: "start", Description: "🏠 Главная"},
		{Command: "cabinet", Description: "👤 Личный кабинет"},
		{Command: "referral", Description: "👥 Пригласить друга"},
		{Command: "bonuses", Description: "🎁 История бонусов"},
	}}); err != nil { log.Printf("set combined bot commands: %v", err) }
	if updated, err := store.RecalculateOwnerFlags(parent); err != nil {
		log.Printf("NO ALIBI owner flags recalculation failed: %v", err)
	} else if updated > 0 { log.Printf("NO ALIBI owner flags recalculated: %d message(s)", updated) }

	ctx, cancel := context.WithCancel(parent)
	engine := &Engine{bot:b, store:store, access:access, mediaMaxBytes:int64(cfg.MediaMaxMB)<<20, webPublicURL:strings.TrimSpace(cfg.WebPublicURL), webToken:strings.TrimSpace(cfg.WebToken), cancel:cancel}
	startPhotoRetentionWorker(ctx, store, cfg.PhotoRetentionDays, time.Hour)
	startMediaBackfillWorker(ctx, store, b, engine.mediaMaxBytes,
		time.Duration(cfg.MediaBackfillIntervalSec)*time.Second,
		cfg.MediaBackfillBatch, time.Duration(cfg.MediaBackfillLookbackHours)*time.Hour)
	engine.web = NewWebServer(store, b, cfg.WebAddr, cfg.WebToken, engine.mediaMaxBytes)
	go func() {
		if err := engine.web.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("NO ALIBI web server stopped: %v", err)
			cancel()
		}
	}()
	if strings.TrimSpace(cfg.WebPublicURL) != "" { log.Printf("NO ALIBI web UI: %s", cfg.WebPublicURL) }
	return engine, nil
}

func (e *Engine) HandleUpdate(ctx context.Context, raw []byte) error {
	if e == nil { return nil }
	var update models.Update
	if err := json.Unmarshal(raw, &update); err != nil { return fmt.Errorf("decode NO ALIBI update: %w", err) }
	handleUpdate(ctx, e.bot, &update, e.store, e.access, e.mediaMaxBytes, e.webPublicURL, e.webToken)
	return nil
}

func (e *Engine) Close(ctx context.Context) error {
	if e == nil { return nil }
	if e.cancel != nil { e.cancel() }
	var err error
	if e.web != nil { err = e.web.Shutdown(ctx) }
	if e.store != nil { e.store.Close() }
	return err
}

func (e *Engine) ListSubscribersForAdmin(ctx context.Context, search string) ([]NoAlibiSubscriberSummary, error) {
	if e == nil || e.store == nil { return nil, errors.New("NO ALIBI is not initialized") }
	return e.store.ListSubscribersForAdmin(ctx, search)
}
func (e *Engine) GrantSubscriberSubscription(ctx context.Context, userID int64, days int) (time.Time, error) {
	if e == nil || e.store == nil {
		return time.Time{}, errors.New("NO ALIBI is not initialized")
	}
	return e.store.GrantSubscriberSubscription(ctx, userID, days)
}

// NotifySubscriberArchive reveals the recent changes archived while access was
// locked. Only the account owner is notified; archived media is resent when Telegram
// still permits access to its file_id.
func (e *Engine) NotifySubscriberArchive(ctx context.Context, userID int64) error {
	if e == nil || e.store == nil || e.bot == nil {
		return errors.New("NO ALIBI is not initialized")
	}
	changes, err := e.store.ListArchivedChangesForSubscriber(ctx, userID, 50)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		sendNotification(ctx, e.bot, userID, "✅ Доступ активирован. Событий, сохранённых в период блокировки, нет.")
		return nil
	}
	sendNotification(ctx, e.bot, userID, fmt.Sprintf(
		"✅ <b>Доступ активирован.</b> Найдено сохранённых событий за последние 30 дней: <b>%d</b>. Ниже отправляю содержимое.",
		len(changes),
	))
	deliveredEventIDs := make([]int64, 0, len(changes))
	for _, item := range changes {
		sender := item.FromUsername
		if sender != "" {
			sender = "@" + sender
		} else if item.FromName != "" {
			sender = item.FromName
		} else {
			sender = "Собеседник"
		}
		action := "после изменения"
		if item.EventType == "edited_before" {
			action = "до изменения"
		} else if item.EventType == "deleted" {
			action = "удалено"
		} else if item.EventType == "reply_backup" {
			action = "сохранено по ответу"
		}
		content := item.Text
		if content == "" {
			content = item.Caption
		}
		if content == "" && item.MediaType != "" {
			content = "Медиа: " + mediaTypeLabel(item.MediaType)
		}
		if content == "" {
			content = "Содержимое недоступно"
		}
		sendNotification(ctx, e.bot, userID, fmt.Sprintf(
			"🗂 <b>%s</b>\n<b>Чат:</b> %s\n<b>От:</b> %s\n<b>Сообщение #%d:</b>\n<blockquote>%s</blockquote>",
			action, escapeHTML(item.ChatTitle), escapeHTML(sender), item.MessageID, escapeHTML(content),
		))
		if item.MediaType != "" && item.MediaFileID != "" {
			stored := StoredMessage{
				MessageID: item.MessageID,
				ChatTitle: item.ChatTitle,
				FromUsername: item.FromUsername,
				FromName: item.FromName,
				MediaType: item.MediaType,
				MediaFileID: item.MediaFileID,
				Caption: item.Caption,
			}
			if sendErr := sendStoredMedia(ctx, e.bot, userID, stored, "📎 Архивное медиа"); sendErr != nil {
				log.Printf("failed to restore archived media for subscriber %d message %d: %v", userID, item.MessageID, sendErr)
				sendNotification(ctx, e.bot, userID, "⚠️ Текст и событие восстановлены, но Telegram больше не отдаёт файл этого медиа.")
			}
		}
		deliveredEventIDs = append(deliveredEventIDs, item.EventID)
	}
	if err := e.store.MarkArchivedEventsDelivered(ctx, deliveredEventIDs); err != nil {
		return fmt.Errorf("mark restored archive events as delivered: %w", err)
	}
	return nil
}
