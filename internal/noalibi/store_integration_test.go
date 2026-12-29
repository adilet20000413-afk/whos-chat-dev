package noalibi

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestPostgresStoreSchemaTrialAndLockedArchiveLifecycle(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schema := fmt.Sprintf("noalibi_ci_%d", time.Now().UnixNano())
	store, err := NewMessageStore(ctx, dsn, schema)
	if err != nil {
		t.Fatalf("create first store schema: %v", err)
	}
	defer func() {
		_, _ = store.db.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		store.Close()
	}()

	// Startup must be idempotent: a second instance can initialize the same schema.
	second, err := NewMessageStore(ctx, dsn, schema)
	if err != nil {
		t.Fatalf("reinitialize store schema: %v", err)
	}
	second.Close()

	const ownerID int64 = 991234567
	if err := store.UpsertSubscriber(ctx, ownerID, "owner", "Archive Owner", false, ownerID); err != nil {
		t.Fatalf("insert subscriber: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := store.EnsureTrial(ctx, ownerID, now); err != nil {
		t.Fatalf("start first trial: %v", err)
	}
	if err := store.EnsureTrial(ctx, ownerID, now.Add(24*time.Hour)); err != nil {
		t.Fatalf("reconnect trial: %v", err)
	}
	var trialStarted, trialEnds time.Time
	if err := store.db.QueryRow(ctx, "SELECT trial_started_at, trial_ends_at FROM bot_subscribers WHERE user_id=$1", ownerID).Scan(&trialStarted, &trialEnds); err != nil {
		t.Fatalf("read trial timestamps: %v", err)
	}
	if !trialStarted.Equal(now) || !trialEnds.Equal(now.Add(48*time.Hour)) {
		t.Fatalf("trial renewed or has wrong duration: started=%s ends=%s", trialStarted, trialEnds)
	}

	const invitedID int64 = 991234572
	if err := store.UpsertSubscriber(ctx, invitedID, "friend", "Invited Friend", false, invitedID); err != nil {
		t.Fatalf("insert referred subscriber: %v", err)
	}
	if registered, err := store.RegisterReferral(ctx, ownerID, invitedID); err != nil || !registered {
		t.Fatalf("register referral: registered=%t err=%v", registered, err)
	}
	if inviterID, granted, err := store.CompleteReferral(ctx, invitedID); err != nil || !granted || inviterID != ownerID {
		t.Fatalf("complete referral: inviter=%d granted=%t err=%v", inviterID, granted, err)
	}
	if _, granted, err := store.CompleteReferral(ctx, invitedID); err != nil || granted {
		t.Fatalf("referral bonus was granted more than once: granted=%t err=%v", granted, err)
	}
	subscriptionUntil, err := store.GrantSubscriberSubscription(ctx, invitedID, 7)
	if err != nil {
		t.Fatalf("grant 7-day subscription: %v", err)
	}
	remaining := time.Until(subscriptionUntil)
	if remaining < 6*24*time.Hour || remaining > 7*24*time.Hour+time.Minute {
		t.Fatalf("7-day subscription has unexpected remaining time: %s", remaining)
	}

	if err := store.UpsertBusinessAccount(ctx, "ci-business-connection", ownerID, "owner", "Archive Owner", ownerID, true, now); err != nil {
		t.Fatalf("insert business connection: %v", err)
	}
	base := MessageSnapshot{
		BusinessConnectionID: "ci-business-connection",
		ChatID: 991234568,
		ChatTitle: "Integration chat",
		MessageID: 991234569,
		FromUserID: 991234570,
		FromUsername: "partner",
		FromName: "Partner",
		Text: "before edit",
		EventTime: now,
	}
	if err := store.SaveMessage(ctx, base, "created"); err != nil {
		t.Fatalf("save original message: %v", err)
	}
	if err := store.RecordEditBeforeSnapshot(ctx, base.BusinessConnectionID, base.ChatID, base.MessageID, true); err != nil {
		t.Fatalf("save pre-edit snapshot: %v", err)
	}
	edited := base
	edited.Text = "after edit"
	edited.EventTime = now.Add(time.Minute)
	if err := store.SaveMessage(ctx, edited, "edited"); err != nil {
		t.Fatalf("save edited message: %v", err)
	}
	if err := store.MarkLatestArchiveEventLocked(ctx, edited.BusinessConnectionID, edited.ChatID, edited.MessageID, "edited"); err != nil {
		t.Fatalf("mark edited event locked: %v", err)
	}
	if err := store.RecordReplyBackupEvent(ctx, edited.BusinessConnectionID, edited.ChatID, edited.MessageID, true); err != nil {
		t.Fatalf("record locked reply backup: %v", err)
	}

	changes, err := store.ListArchivedChangesForSubscriber(ctx, ownerID, 50)
	if err != nil {
		t.Fatalf("list locked events: %v", err)
	}
	if len(changes) != 3 {
		t.Fatalf("locked event count = %d, want 3", len(changes))
	}
	gotTypes := map[string]bool{}
	gotTexts := map[string]bool{}
	ids := make([]int64, 0, len(changes))
	for _, change := range changes {
		gotTypes[change.EventType] = true
		gotTexts[change.Text] = true
		ids = append(ids, change.EventID)
	}
	for _, eventType := range []string{"edited_before", "edited", "reply_backup"} {
		if !gotTypes[eventType] {
			t.Errorf("locked event type %q not returned", eventType)
		}
	}
	if !gotTexts["before edit"] || !gotTexts["after edit"] {
		t.Errorf("both original and edited text must be retained; got %#v", gotTexts)
	}
	if err := store.MarkArchivedEventsDelivered(ctx, ids); err != nil {
		t.Fatalf("mark locked events delivered: %v", err)
	}
	changes, err = store.ListArchivedChangesForSubscriber(ctx, ownerID, 50)
	if err != nil {
		t.Fatalf("list after delivery: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("delivered events were returned again: %d", len(changes))
	}

	if err := store.SaveMessage(ctx, MessageSnapshot{
		BusinessConnectionID: "ci-business-connection",
		ChatID: 991234568,
		ChatTitle: "Integration chat",
		MessageID: 991234571,
		FromUserID: ownerID,
		Text: "media retention sample",
		MediaType: "photo",
		MediaFileID: "ci-file-id",
		MediaBytes: []byte("fake-image-data"),
		EventTime: time.Now().UTC(),
	}, "created"); err != nil {
		t.Fatalf("save media retention sample: %v", err)
	}
	// Make the media payload older than 30 days while keeping the message and
	// event rows recent. Retention must erase both the bytes and Telegram file IDs.
	if _, err := store.db.Exec(ctx, `
		UPDATE messages SET media_captured_at = NOW() - INTERVAL '31 days', updated_at = NOW()
		WHERE business_connection_id='ci-business-connection' AND chat_id=991234568 AND message_id=991234571`); err != nil {
		t.Fatalf("age message media capture timestamp: %v", err)
	}
	if _, err := store.db.Exec(ctx, `
		UPDATE message_events SET media_captured_at = NOW() - INTERVAL '31 days', archived_at = NOW()
		WHERE business_connection_id='ci-business-connection' AND chat_id=991234568 AND message_id=991234571 AND event_type='created'`); err != nil {
		t.Fatalf("age event media capture timestamp: %v", err)
	}
	cutoff := time.Now().UTC().Add(-30 * 24 * time.Hour)
	counts, err := store.PurgeExpiredArchiveData(ctx, cutoff)
	if err != nil {
		t.Fatalf("run media retention cleanup: %v", err)
	}
	if counts.Media < 2 {
		t.Fatalf("expected message and event media references to expire, got %+v", counts)
	}
	var messageFileID string
	var messageBytes []byte
	if err := store.db.QueryRow(ctx, `SELECT media_file_id, media_bytes FROM messages WHERE business_connection_id='ci-business-connection' AND chat_id=991234568 AND message_id=991234571`).Scan(&messageFileID, &messageBytes); err != nil {
		t.Fatalf("read media row after cleanup: %v", err)
	}
	if messageFileID != "" || len(messageBytes) != 0 {
		t.Fatalf("expired message media remains recoverable: file_id=%q bytes=%d", messageFileID, len(messageBytes))
	}
	var eventFileID string
	if err := store.db.QueryRow(ctx, `SELECT media_file_id FROM message_events WHERE business_connection_id='ci-business-connection' AND chat_id=991234568 AND message_id=991234571 AND event_type='created'`).Scan(&eventFileID); err != nil {
		t.Fatalf("read event media after cleanup: %v", err)
	}
	if eventFileID != "" {
		t.Fatalf("expired event media file_id remains recoverable: %q", eventFileID)
	}

	// Independently expire the stored message and event records themselves.
	if _, err := store.db.Exec(ctx, `
		UPDATE messages SET updated_at = NOW() - INTERVAL '31 days'
		WHERE business_connection_id='ci-business-connection' AND chat_id=991234568 AND message_id=991234571`); err != nil {
		t.Fatalf("age message row: %v", err)
	}
	if _, err := store.db.Exec(ctx, `
		UPDATE message_events SET archived_at = NOW() - INTERVAL '31 days'
		WHERE business_connection_id='ci-business-connection' AND chat_id=991234568 AND message_id=991234571`); err != nil {
		t.Fatalf("age message event rows: %v", err)
	}
	counts, err = store.PurgeExpiredArchiveData(ctx, cutoff)
	if err != nil {
		t.Fatalf("run record retention cleanup: %v", err)
	}
	if counts.Messages == 0 || counts.Events == 0 {
		t.Fatalf("retention did not clean old archive rows: %+v", counts)
	}
}

func TestGrantSubscriberSubscriptionAcceptsOnlyPublishedDurations(t *testing.T) {
	for _, days := range []int{7, 14, 21, 30} {
		if err := validSubscriptionDays(days); err != nil {
			t.Errorf("published subscription duration %d was rejected: %v", days, err)
		}
	}
	for _, days := range []int{0, 1, 6, 8, 28, 31, -7} {
		if err := validSubscriptionDays(days); err == nil {
			t.Errorf("unpublished subscription duration %d was accepted", days)
		}
	}
}
