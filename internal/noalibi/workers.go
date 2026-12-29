package noalibi

import (
	"context"
	"log"
	"time"

	"github.com/go-telegram/bot"
)

func startPhotoRetentionWorker(ctx context.Context, store *MessageStore, retentionDays int, interval time.Duration) {
	if retentionDays <= 0 || interval <= 0 { return }
	runCleanup := func() {
		cutoff := time.Now().UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
		counts, err := store.PurgeExpiredArchiveData(ctx, cutoff)
		if err != nil { log.Printf("archive retention cleanup failed: %v", err); return }
		if counts.Messages+counts.Events+counts.Media > 0 {
			log.Printf("archive retention cleanup: removed %d message(s), %d event(s), %d media payload(s) older than %d day(s)", counts.Messages, counts.Events, counts.Media, retentionDays)
		}
	}
	runCleanup()
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for { select { case <-ctx.Done(): return; case <-ticker.C: runCleanup() } }
	}()
}

func startMediaBackfillWorker(ctx context.Context, store *MessageStore, b *bot.Bot, maxMediaBytes int64, interval time.Duration, batch int, lookback time.Duration) {
	if store == nil || b == nil || maxMediaBytes <= 0 || interval <= 0 || batch <= 0 || lookback <= 0 { return }
	runBackfill := func() {
		pending, err := store.PendingMediaWithoutBytes(ctx, batch, lookback)
		if err != nil { log.Printf("media backfill query failed: %v", err); return }
		updatedCount := 0
		for _, msg := range pending {
			if msg.MediaFileID == "" { continue }
			downloaded, err := downloadTelegramFileWithRetry(ctx, b, msg.MediaFileID, maxMediaBytes, 6, 300*time.Millisecond)
			if err != nil || len(downloaded.Data) == 0 { continue }
			updated, err := store.UpdateMediaPayload(ctx, msg.BusinessConnectionID, msg.ChatID, msg.MessageID, downloaded.Filename, downloaded.MIME, downloaded.Data)
			if err != nil { log.Printf("media backfill persist failed for message %d: %v", msg.MessageID, err); continue }
			if updated { updatedCount++ }
		}
		if updatedCount > 0 { log.Printf("media backfill: hydrated %d message(s)", updatedCount) }
	}
	runBackfill()
	ticker := time.NewTicker(interval)
	go func() { defer ticker.Stop(); for { select { case <-ctx.Done(): return; case <-ticker.C: runBackfill() } } }()
}
