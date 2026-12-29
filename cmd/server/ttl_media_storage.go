package main

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net/http"
    "strings"
    "time"

    "github.com/jackc/pgx/v5/pgxpool"
)

const ttlMediaMaxBytes = 20 << 20

type ttlGetFileResponse struct {
    OK bool `json:"ok"`
    Result struct {
        FilePath string `json:"file_path"`
    } `json:"result"`
}

// archiveAvailableTTLMedia downloads a file only when Telegram's official
// Bot API provides a usable file_id and the connected owner has enabled sharing.
func archiveAvailableTTLMedia(
    ctx context.Context,
    db *pgxpool.Pool,
    token string,
    accountID, ownerID, chatID, messageID int64,
    kind, fileID string,
    ttlSeconds int,
    sentAt time.Time,
) error {
    if db == nil || token == "" {
        return errors.New("database or bot token unavailable")
    }
    if accountID <= 0 || ownerID <= 0 || chatID == 0 || messageID <= 0 {
        return errors.New("invalid message identity")
    }
    if kind != "photo" && kind != "video" {
        return errors.New("unsupported media type")
    }
    if fileID == "" || ttlSeconds <= 0 {
        return errors.New("Telegram did not provide TTL metadata or file_id")
    }

    var allowed bool
    if err := db.QueryRow(ctx, `
        SELECT EXISTS (
            SELECT 1 FROM business_accounts
            WHERE id=$1 AND owner_user_id=$2
              AND is_enabled=TRUE
              AND sharing_enabled=TRUE
              AND can_read_messages=TRUE
        )`, accountID, ownerID).Scan(&allowed); err != nil {
        return err
    }
    if !allowed {
        return errors.New("account owner has not enabled sharing")
    }

    client := &http.Client{Timeout: 45 * time.Second}
    apiURL := "https://api.telegram.org/bot" + token + "/getFile"
    requestBody := fmt.Sprintf(`{"file_id":%q}`, fileID)
    req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL,
        io.NopCloser(strings.NewReader(requestBody)))
    if err != nil {
        return err
    }
    req.Header.Set("Content-Type", "application/json")

    resp, err := client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("Telegram getFile HTTP %d", resp.StatusCode)
    }

    var fileInfo ttlGetFileResponse
    if err := json.NewDecoder(resp.Body).Decode(&fileInfo); err != nil {
        return err
    }
    if !fileInfo.OK || fileInfo.Result.FilePath == "" {
        return errors.New("Telegram file is unavailable to this bot")
    }

    fileURL := "https://api.telegram.org/file/bot" + token + "/" + fileInfo.Result.FilePath
    downloadReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
    if err != nil {
        return err
    }
    fileResp, err := client.Do(downloadReq)
    if err != nil {
        return err
    }
    defer fileResp.Body.Close()
    if fileResp.StatusCode != http.StatusOK {
        return fmt.Errorf("Telegram file download HTTP %d", fileResp.StatusCode)
    }

    data, err := io.ReadAll(io.LimitReader(fileResp.Body, ttlMediaMaxBytes+1))
    if err != nil {
        return err
    }
    if len(data) == 0 || len(data) > ttlMediaMaxBytes {
        return errors.New("file is empty or exceeds 20 MB Bot API download limit")
    }
    mimeType := http.DetectContentType(data)
    if sentAt.IsZero() {
        sentAt = time.Now().UTC()
    }

    _, err = db.Exec(ctx, `
        INSERT INTO ttl_media_events (
            account_id, owner_user_id, chat_id, telegram_message_id,
            media_kind, media_file_id, ttl_seconds, media_bytes,
            mime_type, file_size, sent_at, stored_at
        )
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NOW())
        ON CONFLICT (account_id, chat_id, telegram_message_id)
        DO UPDATE SET
            media_file_id=EXCLUDED.media_file_id,
            media_bytes=EXCLUDED.media_bytes,
            mime_type=EXCLUDED.mime_type,
            file_size=EXCLUDED.file_size,
            stored_at=NOW()
    `, accountID, ownerID, chatID, messageID, kind, fileID,
        ttlSeconds, data, mimeType, len(data), sentAt)
    return err
}
