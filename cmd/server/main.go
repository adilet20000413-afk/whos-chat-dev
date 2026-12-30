package main

import (
 "bytes"
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "crypto/subtle"
 "database/sql"
 "encoding/hex"
 "encoding/csv"
 "encoding/json"
 "errors"
 "fmt"
 "path/filepath"
 "io"
 "log"
 "net/http"
 "net/url"
 "os"
 "sort"
 "strconv"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgxpool"
	"whos-chat/internal/noalibi"
)

type App struct { db *pgxpool.Pool; token, webhookSecret, adminID string; noalibi *noalibi.Engine }
var ErrBusinessAccountLimit = errors.New("WHO'S CHAT supports at most three enabled Business accounts")
type TGUser struct { ID int64 `json:"id"`; Username string `json:"username"`; FirstName string `json:"first_name"`; LastName string `json:"last_name"` }
type TGChat struct { ID int64 `json:"id"`; Type string `json:"type"`; Title string `json:"title"`; Username string `json:"username"`; FirstName string `json:"first_name"`; LastName string `json:"last_name"` }
type TGMessage struct {
 HasProtectedContent bool `json:"has_protected_content"`; ReplyToMessage *TGMessage `json:"reply_to_message"`
 MessageID int64 `json:"message_id"`; Date int64 `json:"date"`; Text string `json:"text"`; Caption string `json:"caption"`; Chat TGChat `json:"chat"`; From *TGUser `json:"from"`; BusinessConnectionID string `json:"business_connection_id"`
 Photo []struct{FileID string `json:"file_id"`} `json:"photo"`
 Video *struct{FileID string `json:"file_id"`} `json:"video"`
 VideoNote *struct{FileID string `json:"file_id"`} `json:"video_note"`
 Animation *struct{FileID string `json:"file_id"`} `json:"animation"`
 Sticker *struct{FileID string `json:"file_id"`; Emoji string `json:"emoji"`; SetName string `json:"set_name"`; IsAnimated bool `json:"is_animated"`; IsVideo bool `json:"is_video"`} `json:"sticker"`
 Document *struct{FileID string `json:"file_id"`; FileName string `json:"file_name"`; MimeType string `json:"mime_type"`} `json:"document"`
 Voice *struct{FileID string `json:"file_id"`} `json:"voice"`
 Audio *struct{FileID string `json:"file_id"`; Title string `json:"title"`; Performer string `json:"performer"`} `json:"audio"`
 Location *struct{Latitude float64 `json:"latitude"`; Longitude float64 `json:"longitude"`} `json:"location"`
 Venue *struct{Title string `json:"title"`; Address string `json:"address"`; Location struct{Latitude float64 `json:"latitude"`; Longitude float64 `json:"longitude"`} `json:"location"`} `json:"venue"`
 Contact *struct{PhoneNumber string `json:"phone_number"`; FirstName string `json:"first_name"`; LastName string `json:"last_name"`} `json:"contact"`
}
type BusinessConnection struct { ID string `json:"id"`; User TGUser `json:"user"`; IsEnabled bool `json:"is_enabled"`; Rights struct { CanReply bool `json:"can_reply"`; CanReadMessages bool `json:"can_read_messages"` } `json:"rights"` }
type DeletedBusinessMessages struct { BusinessConnectionID string `json:"business_connection_id"`; Chat TGChat `json:"chat"`; MessageIDs []int64 `json:"message_ids"` }
type Update struct { BusinessConnection *BusinessConnection `json:"business_connection"`; BusinessMessage *TGMessage `json:"business_message"`; EditedBusinessMessage *TGMessage `json:"edited_business_message"`; DeletedBusinessMessages *DeletedBusinessMessages `json:"deleted_business_messages"`; Message *TGMessage `json:"message"`; EditedMessage *TGMessage `json:"edited_message"`; ChannelPost *TGMessage `json:"channel_post"`; EditedChannelPost *TGMessage `json:"edited_channel_post"` }

func main() {
 ctx:=context.Background(); dsn:=os.Getenv("DATABASE_URL"); if dsn=="" { log.Fatal("DATABASE_URL is required") }
 db,err:=pgxpool.New(ctx,dsn); if err!=nil { log.Fatal(err) }; defer db.Close()
 if err=db.Ping(ctx); err!=nil { log.Fatal(err) }
 token:=os.Getenv("BOT_TOKEN"); secret:=os.Getenv("WEBHOOK_SECRET"); adminID:=os.Getenv("ADMIN_TELEGRAM_ID")
 if token=="" || secret=="" || adminID=="" || adminID=="0" { log.Fatal("BOT_TOKEN, WEBHOOK_SECRET and ADMIN_TELEGRAM_ID are required") }
 for _, migrationName := range []string{"001_init.sql","003_admin_licenses.sql","004_license_payments.sql","005_admin_managed_customer_access.sql","006_customer_tariffs.sql","007_unlimited_paid_customer_seats.sql","008_manual_admin_invites.sql"} {
  migration, readErr := os.ReadFile(filepath.Join("migrations",migrationName))
  if readErr != nil { log.Fatalf("read migration %s: %v",migrationName,readErr) }
  if _, execErr := db.Exec(ctx,string(migration),pgx.QueryExecModeSimpleProtocol); execErr != nil { log.Fatalf("apply migration %s: %v",migrationName,execErr) }
 }
 ownerID, parseOwnerErr := strconv.ParseInt(adminID,10,64)
 if parseOwnerErr != nil || ownerID <= 0 { log.Fatal("ADMIN_TELEGRAM_ID must be a positive Telegram user ID") }
 if _,err=db.Exec(ctx,`INSERT INTO service_admins(telegram_user_id,is_active,license_expires_at,license_paid_at,license_amount_som,customer_limit) VALUES($1,TRUE,NOW()+INTERVAL '100 years',NOW(),0,10) ON CONFLICT(telegram_user_id) DO UPDATE SET is_active=TRUE,license_expires_at=GREATEST(COALESCE(service_admins.license_expires_at,NOW()),NOW()+INTERVAL '100 years')`,ownerID);err!=nil { log.Fatalf("ensure owner account: %v",err) }
 // Both products share one PostgreSQL database by default. NO ALIBI tables
 // are isolated in their own schema; an explicit URL override remains optional.
 noalibiDB:=strings.TrimSpace(os.Getenv("NOALIBI_DATABASE_URL"))
 if noalibiDB=="" { noalibiDB=dsn }
 noalibiSchema:=envOr("NOALIBI_DB_SCHEMA","noalibi")
 noalibiEngine,err:=noalibi.NewEngine(ctx,noalibi.Config{
  BotToken:token, AdminUserID:firstNonEmpty(os.Getenv("YOUR_USER_ID"),adminID),
  AdminUserIDs:os.Getenv("ADMIN_USER_IDS"), DatabaseURL:noalibiDB, DatabaseSchema:noalibiSchema,
  WebAddr:envOr("WEB_ADDR",":8090"), WebPublicURL:os.Getenv("WEB_PUBLIC_URL"),
  WebToken:os.Getenv("WEB_UI_TOKEN"), MediaMaxMB:envInt("MEDIA_MAX_MB",50),
  MediaBackfillBatch:envInt("MEDIA_BACKFILL_BATCH",40),
  MediaBackfillIntervalSec:envInt("MEDIA_BACKFILL_INTERVAL_SEC",30),
  MediaBackfillLookbackHours:envInt("MEDIA_BACKFILL_LOOKBACK_HOURS",24),
  PhotoRetentionDays:envInt("PHOTO_RETENTION_DAYS",30),
 })
 if err!=nil { log.Fatalf("initialize embedded NO ALIBI: %v",err) }
 defer func(){ shutdownCtx,cancel:=context.WithTimeout(context.Background(),10*time.Second); defer cancel(); if err:=noalibiEngine.Close(shutdownCtx); err!=nil {log.Printf("shutdown NO ALIBI: %v",err)} }()
 a:=&App{db:db,token:token,webhookSecret:secret,adminID:adminID,noalibi:noalibiEngine}
 if miniURL:=os.Getenv("MINI_APP_URL"); strings.HasPrefix(miniURL,"https://") { if err:=configureMiniAppMenu(token,miniURL,adminID); err!=nil {log.Printf("configure Mini App menu button: %v",err)} }
 webhookURL:=strings.TrimSpace(os.Getenv("PUBLIC_WEBHOOK_URL"))
 if webhookURL=="" { log.Fatal("PUBLIC_WEBHOOK_URL is required; configure the public HTTPS /telegram/webhook URL") }
 if err:=registerTelegramWebhook(token,webhookURL,secret); err!=nil { log.Fatalf("register Telegram webhook: %v",err) }
 log.Printf("Telegram webhook registered: %s",webhookURL)
 mux:=http.NewServeMux()
 mux.HandleFunc("/health",func(w http.ResponseWriter,r *http.Request){writeJSON(w,200,map[string]any{"ok":true,"service":"whos-chat"})})
 mux.HandleFunc("/telegram/webhook",a.webhook)
 mux.HandleFunc("/api/accounts",a.accounts)
 mux.HandleFunc("/api/chats",a.chats)
 mux.HandleFunc("/api/messages",a.messages)
 mux.HandleFunc("/api/revisions",a.revisions)
 mux.HandleFunc("/api/export",a.exportChat)
 mux.HandleFunc("/api/media",a.media)
 mux.HandleFunc("/api/revision-media",a.revisionMedia)
 mux.HandleFunc("/api/admin/overview",a.adminPanel)
 mux.HandleFunc("/api/admin/admins",a.adminPanel)
 mux.HandleFunc("/api/admin/owner-invite",a.adminPanel)
 mux.HandleFunc("/api/admin/noalibi-users",a.adminPanel)
 mux.HandleFunc("/api/admin/customers",a.adminPanel)
 mux.Handle("/",http.FileServer(http.Dir("web")))
 port:=os.Getenv("PORT"); if port=="" {port="8080"}
 srv:=&http.Server{Addr:":"+port,Handler:securityHeaders(mux),ReadHeaderTimeout:5*time.Second,IdleTimeout:60*time.Second}
 log.Printf("WHO'S CHAT listening on :%s",port); log.Fatal(srv.ListenAndServe())
}
func securityHeaders(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("X-Frame-Options","SAMEORIGIN");next.ServeHTTP(w,r)})}
func registerTelegramWebhook(token, webhookURL, secret string) error {
 parsed, err := url.Parse(webhookURL)
 if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
  return fmt.Errorf("PUBLIC_WEBHOOK_URL must be a valid HTTPS URL")
 }
 payload, err := json.Marshal(map[string]any{
  "url": webhookURL,
  "secret_token": secret,
  "allowed_updates": []string{"message","edited_message","channel_post","edited_channel_post","callback_query","business_connection","business_message","edited_business_message","deleted_business_messages"},
 })
 if err != nil { return err }
 req, err := http.NewRequest(http.MethodPost,"https://api.telegram.org/bot"+token+"/setWebhook",strings.NewReader(string(payload)))
 if err != nil { return err }
 req.Header.Set("Content-Type","application/json")
 client := &http.Client{Timeout: 15*time.Second}
 resp, err := client.Do(req)
 if err != nil { return err }
 defer resp.Body.Close()
 var result struct { OK bool `json:"ok"`; Description string `json:"description"` }
 if err := json.NewDecoder(resp.Body).Decode(&result); err != nil { return fmt.Errorf("Telegram setWebhook returned HTTP %d: %w",resp.StatusCode,err) }
 if resp.StatusCode < 200 || resp.StatusCode >= 300 || !result.OK {
  return fmt.Errorf("Telegram setWebhook rejected request (HTTP %d): %s",resp.StatusCode,result.Description)
 }
 return nil
}
func writeJSON(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func (a *App) webhook(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {http.Error(w,"method not allowed",405);return}
 if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token")),[]byte(a.webhookSecret))!=1 {http.Error(w,"unauthorized",401);return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<20); defer r.Body.Close(); raw,err:=io.ReadAll(r.Body);if err!=nil{http.Error(w,"invalid body",400);return}
 var u Update;if json.Unmarshal(raw,&u)!=nil{http.Error(w,"invalid json",400);return}
 ctx:=r.Context()
 if u.BusinessConnection!=nil {if err:=a.saveConnection(ctx,*u.BusinessConnection);err!=nil{if errors.Is(err,ErrBusinessAccountLimit){a.sendTelegram(u.BusinessConnection.User.ID,"Достигнут лимит: одновременно можно подключить не более трёх Business-аккаунтов. Отключите один из текущих аккаунтов и повторите подключение.");if err:=a.dispatchToNoAlibi(ctx,raw,u);err!=nil{log.Printf("dispatch update to NO ALIBI: %v",err);http.Error(w,"NO ALIBI unavailable",502);return};writeJSON(w,200,map[string]bool{"ok":true});return};log.Printf("save connection: %v",err);http.Error(w,"database error",500);return}}
 if u.Message!=nil {
  if a.handleAccessCommand(ctx,*u.Message) { writeJSON(w,200,map[string]bool{"ok":true}); return }
  a.handleOwnerCommand(ctx,*u.Message)
 }
 if u.BusinessMessage!=nil {if err:=a.saveBusinessMessage(ctx,*u.BusinessMessage,false);err!=nil&&!errors.Is(err,pgx.ErrNoRows){log.Printf("save business message: %v",err);http.Error(w,"database error",500);return}}
 if u.EditedBusinessMessage!=nil {if err:=a.saveBusinessMessage(ctx,*u.EditedBusinessMessage,true);err!=nil&&!errors.Is(err,pgx.ErrNoRows){log.Printf("save edited message: %v",err);http.Error(w,"database error",500);return}}
 if u.DeletedBusinessMessages!=nil {if err:=a.markDeleted(ctx,*u.DeletedBusinessMessages);err!=nil&&!errors.Is(err,pgx.ErrNoRows){log.Printf("mark deleted: %v",err);http.Error(w,"database error",500);return}}
 if err:=a.dispatchToNoAlibi(ctx,raw,u);err!=nil{log.Printf("dispatch update to NO ALIBI: %v",err);http.Error(w,"NO ALIBI unavailable",502);return}
 writeJSON(w,200,map[string]bool{"ok":true})
}
func (a *App) dispatchToNoAlibi(ctx context.Context, raw []byte, u Update) error {
 if u.Message != nil && strings.TrimSpace(u.Message.Text) != "" {
  fields:=strings.Fields(u.Message.Text)
  if len(fields)>0 {
   command:=strings.ToLower(strings.Split(fields[0],"@")[0])
   // Consent commands are exclusively handled by WHO'S CHAT.
   if command=="/share" || command=="/stop_share" { return nil }
  }
 }
 if a.noalibi==nil { return fmt.Errorf("embedded NO ALIBI engine is not initialized") }
 return a.noalibi.HandleUpdate(ctx,raw)
}

func firstNonEmpty(values ...string) string {
 for _, value:=range values { if strings.TrimSpace(value)!="" { return strings.TrimSpace(value) } }
 return ""
}
func envOr(key, fallback string) string {
 if value:=strings.TrimSpace(os.Getenv(key)); value!="" { return value }
 return fallback
}
func envInt(key string, fallback int) int {
 value:=strings.TrimSpace(os.Getenv(key)); if value=="" { return fallback }
 parsed,err:=strconv.Atoi(value); if err!=nil || parsed<=0 { return fallback }
 return parsed
}
func (a *App) saveConnection(ctx context.Context,c BusinessConnection)error{
 tx,err:=a.db.Begin(ctx); if err!=nil{return err}; defer tx.Rollback(ctx)
 // Serialize connection updates and enforce the cap for both new and re-enabled accounts.
 if _,err=tx.Exec(ctx,`SELECT pg_advisory_xact_lock(731904221)`); err!=nil{return err}
 if c.IsEnabled {
  var count int
  if err=tx.QueryRow(ctx,`SELECT COUNT(*) FROM business_accounts WHERE is_enabled=TRUE AND connection_id<>$1`,c.ID).Scan(&count); err!=nil{return err}
  if count>=3 { return ErrBusinessAccountLimit }
 }
 _,err=tx.Exec(ctx,`INSERT INTO business_accounts(connection_id,owner_user_id,owner_username,owner_first_name,is_enabled,can_read_messages,can_reply,sharing_enabled,customer_user_id,admin_user_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$5 AND $6,
  (SELECT c.telegram_user_id FROM invited_customers c WHERE c.telegram_user_id=$2 LIMIT 1),
  (SELECT c.admin_user_id FROM invited_customers c WHERE c.telegram_user_id=$2 LIMIT 1))
 ON CONFLICT(connection_id) DO UPDATE SET owner_user_id=EXCLUDED.owner_user_id,owner_username=EXCLUDED.owner_username,owner_first_name=EXCLUDED.owner_first_name,is_enabled=EXCLUDED.is_enabled,can_read_messages=EXCLUDED.can_read_messages,can_reply=EXCLUDED.can_reply,sharing_enabled=(EXCLUDED.is_enabled AND EXCLUDED.can_read_messages),customer_user_id=EXCLUDED.customer_user_id,admin_user_id=EXCLUDED.admin_user_id,updated_at=NOW()`,
 c.ID,c.User.ID,c.User.Username,c.User.FirstName,c.IsEnabled,c.Rights.CanReadMessages,c.Rights.CanReply)
 if err!=nil{return err}; return tx.Commit(ctx)
}
func (a *App) handleOwnerCommand(ctx context.Context,m TGMessage){
 if m.From==nil || m.Chat.Type!="private" || a.token=="" {return}
 cmd:=strings.Fields(m.Text);if len(cmd)==0{return}
 switch strings.ToLower(strings.Split(cmd[0],"@")[0]){
 case "/share":
  tag,_:=a.db.Exec(ctx,`UPDATE business_accounts SET sharing_enabled=TRUE,updated_at=NOW() WHERE owner_user_id=$1 AND is_enabled=TRUE AND can_read_messages=TRUE`,m.From.ID)
  if tag.RowsAffected()>0 {a.sendTelegram(m.Chat.ID,"Макулдук кабыл алынды: сизге таандык туташкан жана билдирүүлөрдү окууга уруксаты бар Business аккаунттардын чаттары гана архивделет. Токтотуу үчүн /stop_share жазыңыз.")} else {a.sendTelegram(m.Chat.ID,"Адегенде Telegram Business'те ботту туташтырып, билдирүүлөрдү окууга уруксат бериңиз.")}
 case "/stop_share":
  _,_ = a.db.Exec(ctx,`UPDATE business_accounts SET sharing_enabled=FALSE,updated_at=NOW() WHERE owner_user_id=$1`,m.From.ID)
  a.sendTelegram(m.Chat.ID,"Бөлүшүү токтотулду. Жаңы билдирүүлөр мындан ары сакталбайт.")
  }
}
func (a *App) sendTelegram(chatID int64,text string){
 b,err:=json.Marshal(map[string]any{"chat_id":chatID,"text":text});if err!=nil{log.Printf("encode Telegram reply: %v",err);return}
 req,err:=http.NewRequest(http.MethodPost,"https://api.telegram.org/bot"+a.token+"/sendMessage",strings.NewReader(string(b)));if err!=nil{log.Printf("create Telegram sendMessage request: %v",err);return}
 req.Header.Set("Content-Type","application/json");c:=&http.Client{Timeout:8*time.Second};resp,err:=c.Do(req);if err!=nil{log.Printf("Telegram sendMessage failed: %v",err);return};defer resp.Body.Close()
 var result struct{OK bool `json:"ok"`;Description string `json:"description"`}
 if err:=json.NewDecoder(resp.Body).Decode(&result);err!=nil{log.Printf("decode Telegram sendMessage response: %v",err);return}
 if resp.StatusCode<200||resp.StatusCode>=300||!result.OK{log.Printf("Telegram sendMessage rejected (HTTP %d): %s",resp.StatusCode,result.Description)}
}
func (a *App) saveBusinessMessage(ctx context.Context,m TGMessage,edited bool)error{
 var accountID,ownerID int64
 err:=a.db.QueryRow(ctx,`SELECT id,owner_user_id FROM business_accounts WHERE connection_id=$1 AND is_enabled=TRUE AND sharing_enabled=TRUE AND can_read_messages=TRUE AND (owner_user_id=$2 OR EXISTS(SELECT 1 FROM archive_entitlements e JOIN service_admins s ON s.telegram_user_id=e.admin_user_id AND s.is_active=TRUE AND s.license_expires_at>NOW() WHERE e.customer_user_id=business_accounts.customer_user_id AND e.admin_user_id=business_accounts.admin_user_id AND e.status='active' AND e.expires_at>NOW()))`,m.BusinessConnectionID,mustParseID(a.adminID)).Scan(&accountID,&ownerID)
 if err!=nil{return err}
 // Archive reply-accessible protected/disappearing media only when it was sent
 // by the owner of this authorized Business connection. Never capture another
 // participant's protected media through a reply.
 if m.ReplyToMessage!=nil && m.ReplyToMessage.HasProtectedContent {
  replied:=*m.ReplyToMessage
  ownerSent:=replied.From!=nil && replied.From.ID==ownerID
  hasSupportedMedia:=len(replied.Photo)>0 || replied.Video!=nil || replied.Voice!=nil || replied.VideoNote!=nil
  if ownerSent && hasSupportedMedia {
   replied.BusinessConnectionID=m.BusinessConnectionID; replied.ReplyToMessage=nil; replied.HasProtectedContent=false
   if err:=a.saveBusinessMessage(ctx,replied,false); err!=nil && !errors.Is(err,pgx.ErrNoRows) {return err}
  }
 }
 title:=strings.TrimSpace(m.Chat.Title);if title==""{title=strings.TrimSpace(m.Chat.FirstName+" "+m.Chat.LastName)}
 body:=m.Text;if body==""{body=m.Caption};kind,file:="",""; fileName,mimeType:="",""; animated:=false
 // Preserve Telegram's original media type so the Mini App can render it appropriately.
 if len(m.Photo)>0{kind="photo";file=m.Photo[len(m.Photo)-1].FileID}
 if m.Video!=nil{kind="video";file=m.Video.FileID}
 if m.VideoNote!=nil{kind="video_note";file=m.VideoNote.FileID}
 if m.Animation!=nil{kind="animation";file=m.Animation.FileID;animated=true;mimeType="video/mp4"}
 if m.Sticker!=nil{kind="sticker";if m.Sticker.IsVideo{kind="sticker_video"}else if m.Sticker.IsAnimated{kind="sticker_animated";animated=true};file=m.Sticker.FileID;fileName=m.Sticker.SetName;if body==""{body=m.Sticker.Emoji}}
 if m.Document!=nil{kind="document";file=m.Document.FileID;fileName=m.Document.FileName;mimeType=m.Document.MimeType;if body==""{body=m.Document.FileName}}
 if m.Voice!=nil{kind="voice";file=m.Voice.FileID;mimeType="audio/ogg"}
 if m.Audio!=nil{kind="audio";file=m.Audio.FileID;mimeType="audio/mpeg";if body==""{body=strings.TrimSpace(m.Audio.Performer+" — "+m.Audio.Title)}}
 if m.Location!=nil{kind="location";body=fmt.Sprintf("📍 %.6f, %.6f",m.Location.Latitude,m.Location.Longitude)}
 if m.Venue!=nil{kind="venue";body="📍 "+m.Venue.Title+" — "+m.Venue.Address}
 if m.Contact!=nil{kind="contact";body="👤 "+strings.TrimSpace(m.Contact.FirstName+" "+m.Contact.LastName)+" "+m.Contact.PhoneNumber}
 mediaBytes,detectedMIME,mediaErr:=a.downloadTelegramMedia(ctx,file); if mediaErr!=nil { log.Printf("media archive skipped for message %d: %v",m.MessageID,mediaErr) }; if mimeType=="" {mimeType=detectedMIME}
 var chatID int64
 err=a.db.QueryRow(ctx,`INSERT INTO chats(account_id,telegram_chat_id,chat_type,title,username,last_message_text,last_message_at) VALUES($1,$2,$3,$4,$5,$6,to_timestamp($7)) ON CONFLICT(account_id,telegram_chat_id) DO UPDATE SET chat_type=EXCLUDED.chat_type,title=EXCLUDED.title,username=EXCLUDED.username,last_message_text=EXCLUDED.last_message_text,last_message_at=EXCLUDED.last_message_at RETURNING id`,accountID,m.Chat.ID,m.Chat.Type,title,m.Chat.Username,body,m.Date).Scan(&chatID);if err!=nil{return err}
 var senderID any;sender:="";direction:="incoming"
 if m.From!=nil{senderID=m.From.ID;sender=strings.TrimSpace(m.From.FirstName+" "+m.From.LastName);if sender==""{sender=m.From.Username};if m.From.ID==ownerID{direction="outgoing"}}
 tx,txErr:=a.db.Begin(ctx);if txErr!=nil{return txErr};defer tx.Rollback(ctx)
 var editedAt any;if edited {
  // Save the previous snapshot before applying the edited Telegram message.
  _,err=tx.Exec(ctx,`INSERT INTO message_revisions(account_id,chat_id,telegram_message_id,sender_name,direction,text,media_kind,media_file_id,media_file_name,media_mime_type,media_is_animated,media_bytes,sent_at,event_type)
   SELECT account_id,chat_id,telegram_message_id,sender_name,direction,text,media_kind,media_file_id,media_file_name,media_mime_type,media_is_animated,media_bytes,sent_at,'edited'
   FROM messages WHERE account_id=$1 AND chat_id=$2 AND telegram_message_id=$3
   AND (text IS DISTINCT FROM $4 OR media_kind IS DISTINCT FROM $5 OR media_file_id IS DISTINCT FROM $6 OR media_file_name IS DISTINCT FROM $7 OR media_mime_type IS DISTINCT FROM $8 OR media_is_animated IS DISTINCT FROM $9)`,
   accountID,chatID,m.MessageID,body,kind,file,fileName,mimeType,animated)
  if err!=nil{return err}
  editedAt=time.Now()
 }
 _,err=tx.Exec(ctx,`INSERT INTO messages(account_id,chat_id,telegram_message_id,sender_user_id,sender_name,direction,text,media_kind,media_file_id,media_file_name,media_mime_type,media_is_animated,media_bytes,media_captured_at,sent_at,edited_at,is_deleted) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,CASE WHEN $13::bytea IS NULL THEN NULL ELSE NOW() END,to_timestamp($14),$15,FALSE) ON CONFLICT(account_id,chat_id,telegram_message_id) DO UPDATE SET text=EXCLUDED.text,media_kind=EXCLUDED.media_kind,media_file_id=EXCLUDED.media_file_id,media_file_name=EXCLUDED.media_file_name,media_mime_type=EXCLUDED.media_mime_type,media_is_animated=EXCLUDED.media_is_animated,media_bytes=COALESCE(EXCLUDED.media_bytes,messages.media_bytes),media_captured_at=COALESCE(EXCLUDED.media_captured_at,messages.media_captured_at),edited_at=CASE WHEN $15::timestamptz IS NULL THEN messages.edited_at ELSE NOW() END,is_deleted=FALSE`,accountID,chatID,m.MessageID,senderID,sender,direction,body,kind,file,fileName,mimeType,animated,mediaBytes,m.Date,editedAt)
 if err!=nil{return err};return tx.Commit(ctx)
}
func (a *App) markDeleted(ctx context.Context,d DeletedBusinessMessages)error{
 var accountID int64;err:=a.db.QueryRow(ctx,`SELECT id FROM business_accounts WHERE connection_id=$1 AND sharing_enabled=TRUE AND is_enabled=TRUE AND can_read_messages=TRUE AND (owner_user_id=$2 OR EXISTS(SELECT 1 FROM archive_entitlements e JOIN service_admins s ON s.telegram_user_id=e.admin_user_id AND s.is_active=TRUE AND s.license_expires_at>NOW() WHERE e.customer_user_id=business_accounts.customer_user_id AND e.admin_user_id=business_accounts.admin_user_id AND e.status='active' AND e.expires_at>NOW()))`,d.BusinessConnectionID,mustParseID(a.adminID)).Scan(&accountID);if err!=nil{return err}
 tx,err:=a.db.Begin(ctx);if err!=nil{return err};defer tx.Rollback(ctx)
 _,err=tx.Exec(ctx,`INSERT INTO message_revisions(account_id,chat_id,telegram_message_id,sender_name,direction,text,media_kind,media_file_id,media_file_name,media_mime_type,media_is_animated,media_bytes,sent_at,event_type)
 SELECT m.account_id,m.chat_id,m.telegram_message_id,m.sender_name,m.direction,m.text,m.media_kind,m.media_file_id,m.media_file_name,m.media_mime_type,m.media_is_animated,m.media_bytes,m.sent_at,'deleted'
 FROM messages m JOIN chats c ON c.id=m.chat_id
 WHERE m.account_id=$1 AND c.telegram_chat_id=$2 AND m.telegram_message_id=ANY($3) AND m.is_deleted=FALSE`,accountID,d.Chat.ID,d.MessageIDs)
 if err!=nil{return err}
 _,err=tx.Exec(ctx,`UPDATE messages m SET is_deleted=TRUE,deleted_at=COALESCE(m.deleted_at,NOW()) FROM chats c WHERE m.chat_id=c.id AND c.account_id=$1 AND c.telegram_chat_id=$2 AND m.telegram_message_id=ANY($3)`,accountID,d.Chat.ID,d.MessageIDs);if err!=nil{return err};return tx.Commit(ctx)
}
func (a *App) authorize(w http.ResponseWriter,r *http.Request)bool{
 if a.adminID==""||a.adminID=="0"||a.token==""{http.Error(w,"authentication is not configured",503);return false}
 initData:=r.Header.Get("X-Telegram-Init-Data");if initData==""{http.Error(w,"Telegram Mini App authentication required",401);return false}
 vals,err:=url.ParseQuery(initData);if err!=nil{http.Error(w,"invalid init data",401);return false}
 hash:=vals.Get("hash");if hash==""{http.Error(w,"missing hash",401);return false};vals.Del("hash")
 keys:=make([]string,0,len(vals));for k:=range vals{keys=append(keys,k)};sort.Strings(keys)
 parts:=make([]string,0,len(keys));for _,k:=range keys{parts=append(parts,k+"="+vals.Get(k))}
 secret:=hmac.New(sha256.New,[]byte("WebAppData"));secret.Write([]byte(a.token))
 mac:=hmac.New(sha256.New,secret.Sum(nil));mac.Write([]byte(strings.Join(parts,"\n")))
 got,err:=hex.DecodeString(hash);if err!=nil||!hmac.Equal(got,mac.Sum(nil)){http.Error(w,"invalid Telegram signature",401);return false}
 authDate,_:=strconv.ParseInt(vals.Get("auth_date"),10,64);if authDate==0||time.Since(time.Unix(authDate,0))>24*time.Hour||time.Unix(authDate,0).After(time.Now().Add(60*time.Second)){http.Error(w,"expired init data",401);return false}
 var user struct{ID int64 `json:"id"`};if json.Unmarshal([]byte(vals.Get("user")),&user)!=nil||user.ID<=0{http.Error(w,"invalid Telegram user",401);return false}
 if strconv.FormatInt(user.ID,10)!=a.adminID {
  var allowed bool
  err=a.db.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM service_admins WHERE telegram_user_id=$1 AND is_active=TRUE AND license_expires_at>NOW())`,user.ID).Scan(&allowed)
  if err!=nil||!allowed{http.Error(w,"active administrator license required",403);return false}
 }
 r.Header.Set("X-Who-Chat-User-ID",strconv.FormatInt(user.ID,10))
 return true
}
func mustUserID(r *http.Request) int64 { id,_:=strconv.ParseInt(r.Header.Get("X-Who-Chat-User-ID"),10,64); return id }
func mustParseID(v string) int64 { id,_:=strconv.ParseInt(v,10,64); return id }
func (a *App) accounts(w http.ResponseWriter,r *http.Request) {
 if !a.authorize(w,r) { return }
 uid:=mustUserID(r)
 rows,err:=a.db.Query(r.Context(),`
 SELECT b.id,b.owner_user_id,b.owner_username,b.owner_first_name,b.is_enabled,b.can_read_messages,b.sharing_enabled
 FROM business_accounts b
 WHERE b.owner_user_id=$1 OR b.customer_user_id=$1 OR EXISTS(
   SELECT 1 FROM invited_customers ic
   JOIN archive_entitlements e ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=b.customer_user_id AND ic.admin_user_id=b.admin_user_id
     AND ($1=$2 OR ic.admin_user_id=$1)
     AND e.status='active' AND e.expires_at>NOW()
 )
 ORDER BY b.connected_at DESC LIMIT 300`,uid,mustParseID(a.adminID))
 if err!=nil { http.Error(w,"database error",500); return }
 defer rows.Close()
 out:=[]map[string]any{}
 for rows.Next() { var id,owner int64; var username,first string; var enabled,canRead,sharing bool
  if rows.Scan(&id,&owner,&username,&first,&enabled,&canRead,&sharing)==nil {
   out=append(out,map[string]any{"id":id,"owner_id":owner,"username":username,"first_name":first,"enabled":enabled,"can_read_messages":canRead,"sharing":sharing})
  }
 }
 writeJSON(w,200,out)
}
func (a *App) chats(w http.ResponseWriter,r *http.Request) {
 if !a.authorize(w,r) { return }
 aid,err:=strconv.ParseInt(r.URL.Query().Get("account_id"),10,64)
 if err!=nil { http.Error(w,"invalid account_id",400); return }
 rows,err:=a.db.Query(r.Context(),`
 SELECT c.id,c.telegram_chat_id,c.chat_type,c.title,c.username,c.last_message_text,c.last_message_at
 FROM chats c JOIN business_accounts a ON a.id=c.account_id
 WHERE c.account_id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE
 AND (a.owner_user_id=$2 OR a.customer_user_id=$2 OR EXISTS(
   SELECT 1 FROM invited_customers ic
   JOIN archive_entitlements e ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=a.customer_user_id AND ic.admin_user_id=a.admin_user_id
     AND ($2=$3 OR ic.admin_user_id=$2)
     AND e.status='active' AND e.expires_at>NOW()
     AND (e.plan='full' OR c.chat_type='private')
 ))
 ORDER BY c.last_message_at DESC NULLS LAST LIMIT 300`,aid,mustUserID(r),mustParseID(a.adminID))
 if err!=nil { http.Error(w,"database error",500); return }
 defer rows.Close()
 out:=[]map[string]any{}
 for rows.Next() { var id,tid int64; var typ,title,user,last string; var at sql.NullTime
  if rows.Scan(&id,&tid,&typ,&title,&user,&last,&at)==nil {
   var ts any; if at.Valid { ts=at.Time }
   chatLink:=""; if strings.TrimSpace(user)!="" { chatLink="https://t.me/"+strings.TrimPrefix(strings.TrimSpace(user),"@") }
   kind:="private"; switch typ { case "group","supergroup": kind="group"; case "channel": kind="channel" }
   out=append(out,map[string]any{"id":id,"telegram_chat_id":tid,"type":typ,"kind":kind,"title":title,"username":user,"link":chatLink,"last_message_text":last,"last_at":ts})
  }
 }
 writeJSON(w,200,out)
}
func (a *App) messages(w http.ResponseWriter,r *http.Request) {
 if !a.authorize(w,r) { return }
 cid,err:=strconv.ParseInt(r.URL.Query().Get("chat_id"),10,64)
 if err!=nil { http.Error(w,"invalid chat_id",400); return }
 rows,err:=a.db.Query(r.Context(),`
 SELECT m.id,m.telegram_message_id,m.sender_name,m.direction,m.text,m.media_kind,m.media_file_name,m.sent_at,m.is_deleted
 FROM messages m JOIN chats c ON c.id=m.chat_id JOIN business_accounts a ON a.id=c.account_id
 WHERE c.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE
 AND (a.owner_user_id=$2 OR a.customer_user_id=$2 OR EXISTS(
   SELECT 1 FROM invited_customers ic
   JOIN archive_entitlements e ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=a.customer_user_id AND ic.admin_user_id=a.admin_user_id
     AND ($2=$3 OR ic.admin_user_id=$2)
     AND e.status='active' AND e.expires_at>NOW()
     AND (e.plan='full' OR c.chat_type='private')
 ))
 ORDER BY m.sent_at ASC LIMIT 1000`,cid,mustUserID(r),mustParseID(a.adminID))
 if err!=nil { http.Error(w,"database error",500); return }
 defer rows.Close()
 out:=[]map[string]any{}
 for rows.Next() { var id,mid int64; var sender,dir,body,media,mediaFileName string; var at time.Time; var deleted bool
  if rows.Scan(&id,&mid,&sender,&dir,&body,&media,&mediaFileName,&at,&deleted)==nil { out=append(out,map[string]any{"id":id,"telegram_message_id":mid,"sender":sender,"direction":dir,"text":body,"media_kind":media,"media_file_name":mediaFileName,"sent_at":at,"deleted":deleted}) }
 }
 writeJSON(w,200,out)
}
func (a *App) revisions(w http.ResponseWriter,r *http.Request) {
 if !a.authorize(w,r) { return }
 cid,err:=strconv.ParseInt(r.URL.Query().Get("chat_id"),10,64)
 if err!=nil { http.Error(w,"invalid chat_id",400); return }
 rows,err:=a.db.Query(r.Context(),`
 SELECT v.id,v.telegram_message_id,v.sender_name,v.direction,v.text,v.media_kind,v.media_file_id,v.captured_at,v.event_type
 FROM message_revisions v JOIN chats c ON c.id=v.chat_id JOIN business_accounts a ON a.id=c.account_id
 WHERE c.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE
 AND (a.owner_user_id=$2 OR a.customer_user_id=$2 OR EXISTS(
   SELECT 1 FROM invited_customers ic
   JOIN archive_entitlements e ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=a.customer_user_id AND ic.admin_user_id=a.admin_user_id
     AND ($2=$3 OR ic.admin_user_id=$2)
     AND e.status='active' AND e.expires_at>NOW()
     AND (e.plan='full' OR c.chat_type='private')
 ))
 ORDER BY v.captured_at ASC LIMIT 2000`,cid,mustUserID(r),mustParseID(a.adminID))
 if err!=nil { http.Error(w,"database error",500); return }
 defer rows.Close()
 out:=[]map[string]any{}
 for rows.Next() { var id,mid int64; var sender,dir,body,kind,fileID,eventType string; var at time.Time
  if rows.Scan(&id,&mid,&sender,&dir,&body,&kind,&fileID,&at,&eventType)==nil { out=append(out,map[string]any{"id":id,"telegram_message_id":mid,"sender":sender,"direction":dir,"text":body,"media_kind":kind,"media_file_id":fileID,"captured_at":at,"event_type":eventType}) }
 }
 writeJSON(w,200,out)
}
func (a *App) media(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet { http.Error(w,"method not allowed",405); return }
 if !a.authorize(w,r) { return }
 if a.token=="" { http.Error(w,"bot token missing",503); return }
 mid,err:=strconv.ParseInt(r.URL.Query().Get("message_id"),10,64)
 if err!=nil { http.Error(w,"invalid message_id",400); return }
 var fileID,storedMIME,kind string; var storedBytes []byte
 err=a.db.QueryRow(r.Context(),`
 SELECT m.media_file_id,COALESCE(m.media_mime_type,''),m.media_kind,m.media_bytes
 FROM messages m JOIN chats c ON c.id=m.chat_id JOIN business_accounts a ON a.id=c.account_id
 WHERE m.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE
 AND (a.owner_user_id=$2 OR a.customer_user_id=$2 OR EXISTS(
   SELECT 1 FROM invited_customers ic
   JOIN archive_entitlements e ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=a.customer_user_id AND ic.admin_user_id=a.admin_user_id
     AND ($2=$3 OR ic.admin_user_id=$2)
     AND e.status='active' AND e.expires_at>NOW()
     AND (e.plan='full' OR c.chat_type='private')
 ))
 AND m.media_file_id<>''`,mid,mustUserID(r),mustParseID(a.adminID)).Scan(&fileID,&storedMIME,&kind,&storedBytes)
 if err!=nil { http.Error(w,"media not found",404); return }
 data:=storedBytes; mimeType:=mediaContentType(storedMIME,kind)
 if len(data)==0 {
  client:=&http.Client{Timeout:30*time.Second}
  apiURL:="https://api.telegram.org/bot"+a.token+"/getFile?file_id="+url.QueryEscape(fileID)
  req,reqErr:=http.NewRequestWithContext(r.Context(),http.MethodGet,apiURL,nil); if reqErr!=nil { http.Error(w,"telegram unavailable",502); return }
  resp,requestErr:=client.Do(req); if requestErr!=nil { http.Error(w,"telegram unavailable",502); return }; defer resp.Body.Close()
  var payload struct { OK bool `json:"ok"`; Result struct { FilePath string `json:"file_path"` } `json:"result"` }
  if resp.StatusCode!=http.StatusOK || json.NewDecoder(resp.Body).Decode(&payload)!=nil || !payload.OK || payload.Result.FilePath=="" { http.Error(w,"telegram file unavailable",502); return }
  fileURL:="https://api.telegram.org/file/bot"+a.token+"/"+payload.Result.FilePath
  fileReq,requestErr:=http.NewRequestWithContext(r.Context(),http.MethodGet,fileURL,nil); if requestErr!=nil { http.Error(w,"telegram download failed",502); return }
  fr,requestErr:=client.Do(fileReq); if requestErr!=nil { http.Error(w,"telegram download failed",502); return }; defer fr.Body.Close()
  if fr.StatusCode!=http.StatusOK { http.Error(w,"telegram download failed",502); return }
  data,err=io.ReadAll(io.LimitReader(fr.Body,(20<<20)+1)); if err!=nil { http.Error(w,"telegram download failed",502); return }
  if len(data)>20<<20 { http.Error(w,"media exceeds Telegram Bot API download limit",413); return }
  mimeType=mediaContentType(fr.Header.Get("Content-Type"),kind)
 }
 serveMediaContent(w,r,data,mimeType,kind)
}
func (a *App) downloadTelegramMedia(ctx context.Context,fileID string)([]byte,string,error){
 if fileID=="" {return nil,"",nil}
 client:=&http.Client{Timeout:25*time.Second}
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,"https://api.telegram.org/bot"+a.token+"/getFile?file_id="+url.QueryEscape(fileID),nil);if err!=nil{return nil,"",err}
 resp,err:=client.Do(req);if err!=nil{return nil,"",err};defer resp.Body.Close()
 var payload struct{OK bool `json:"ok"`;Result struct{FilePath string `json:"file_path"`} `json:"result"`}
 if resp.StatusCode!=http.StatusOK||json.NewDecoder(resp.Body).Decode(&payload)!=nil||!payload.OK||payload.Result.FilePath=="" {return nil,"",fmt.Errorf("Telegram getFile failed")}
 fileURL:="https://api.telegram.org/file/bot"+a.token+"/"+payload.Result.FilePath
 req,err=http.NewRequestWithContext(ctx,http.MethodGet,fileURL,nil);if err!=nil{return nil,"",err}
 fr,err:=client.Do(req);if err!=nil{return nil,"",err};defer fr.Body.Close()
 if fr.StatusCode!=http.StatusOK{return nil,"",fmt.Errorf("Telegram media download returned %d",fr.StatusCode)}
 data,err:=io.ReadAll(io.LimitReader(fr.Body,(20<<20)+1));if err!=nil{return nil,"",err}
 if len(data)>20<<20{return nil,"",fmt.Errorf("media exceeds 20 MiB Bot API download limit")}
 return data,fr.Header.Get("Content-Type"),nil
}

func (a *App) revisionMedia(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet { http.Error(w,"method not allowed",405); return }
 if !a.authorize(w,r) { return }
 rid,err:=strconv.ParseInt(r.URL.Query().Get("revision_id"),10,64)
 if err!=nil { http.Error(w,"invalid revision_id",400); return }
 var fileID,mime,kind string; var data []byte
 err=a.db.QueryRow(r.Context(),`
 SELECT v.media_file_id,COALESCE(v.media_mime_type,''),v.media_kind,v.media_bytes
 FROM message_revisions v JOIN chats c ON c.id=v.chat_id JOIN business_accounts a ON a.id=c.account_id
 WHERE v.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE
 AND (a.owner_user_id=$2 OR a.customer_user_id=$2 OR EXISTS(
   SELECT 1 FROM invited_customers ic
   JOIN archive_entitlements e ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=a.customer_user_id AND ic.admin_user_id=a.admin_user_id
     AND ($2=$3 OR ic.admin_user_id=$2)
     AND e.status='active' AND e.expires_at>NOW()
     AND (e.plan='full' OR c.chat_type='private')
 ))
 AND v.media_file_id<>''`,rid,mustUserID(r),mustParseID(a.adminID)).Scan(&fileID,&mime,&kind,&data)
 if err!=nil { http.Error(w,"revision media not found",404); return }
 if len(data)==0 { var detected string; var downloadErr error; data,detected,downloadErr=a.downloadTelegramMedia(r.Context(),fileID); if downloadErr!=nil { http.Error(w,"archived revision media unavailable",502); return }; mime=mediaContentType(firstNonEmpty(detected,mime),kind) }
 serveMediaContent(w,r,data,mediaContentType(mime,kind),kind)
}
func mediaContentType(candidate,kind string)string{
 candidate=strings.TrimSpace(strings.Split(candidate,";")[0])
 if candidate!=""&&candidate!="application/octet-stream"{return candidate}
 switch kind{
 case "video","video_note","animation","sticker_video":return "video/mp4"
 case "photo":return "image/jpeg"
 case "voice":return "audio/ogg"
 case "audio":return "audio/mpeg"
 case "sticker":return "image/webp"
 case "sticker_animated":return "application/x-tgsticker"
 case "document":return "application/octet-stream"
 }
 return "application/octet-stream"
}

func serveMediaContent(w http.ResponseWriter,r *http.Request,data []byte,contentType,kind string){
 if contentType==""{contentType=mediaContentType("",kind)}
 w.Header().Set("Content-Type",contentType)
 w.Header().Set("Cache-Control","private, max-age=300")
 w.Header().Set("Accept-Ranges","bytes")
 name:="media"
 switch kind{
 case "video","video_note","animation","sticker_video":name+=".mp4"
 case "photo":name+=".jpg"
 case "voice":name+=".ogg"
 case "audio":name+=".mp3"
 case "sticker":name+=".webp"
 }
 http.ServeContent(w,r,name,time.Time{},bytes.NewReader(data))
}

func configureMiniAppMenu(token,miniURL,adminID string)error{
 adminChatID,err:=strconv.ParseInt(adminID,10,64);if err!=nil||adminChatID<=0{return fmt.Errorf("ADMIN_TELEGRAM_ID must be a positive numeric Telegram ID")}
 client:=&http.Client{Timeout:8*time.Second}
 setButton:=func(payload map[string]any)error{
  body,marshalErr:=json.Marshal(payload);if marshalErr!=nil{return marshalErr}
  req,reqErr:=http.NewRequest(http.MethodPost,"https://api.telegram.org/bot"+token+"/setChatMenuButton",strings.NewReader(string(body)));if reqErr!=nil{return reqErr}
  req.Header.Set("Content-Type","application/json")
  resp,requestErr:=client.Do(req);if requestErr!=nil{return requestErr};defer resp.Body.Close()
  var result struct{OK bool `json:"ok"`;Description string `json:"description"`}
  if decodeErr:=json.NewDecoder(resp.Body).Decode(&result);decodeErr!=nil{return decodeErr}
  if !result.OK{return fmt.Errorf("Telegram setChatMenuButton: %s",result.Description)}
  return nil
 }
 // Remove any previously configured global button; expose the archive only to the administrator.
 if err=setButton(map[string]any{"menu_button":map[string]any{"type":"default"}});err!=nil{return err}
 return setButton(map[string]any{"chat_id":adminChatID,"menu_button":map[string]any{"type":"web_app","text":"Архив","web_app":map[string]string{"url":miniURL}}})
}

func (a *App) exportChat(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet { http.Error(w,"method not allowed",405); return }
 if !a.authorize(w,r) { return }
 cid,err:=strconv.ParseInt(r.URL.Query().Get("chat_id"),10,64)
 if err!=nil || cid<=0 { http.Error(w,"invalid chat_id",400); return }
 rows,err:=a.db.Query(r.Context(),`
 SELECT m.telegram_message_id,m.sender_name,m.direction,m.text,m.media_kind,m.media_file_name,m.sent_at,m.edited_at,m.is_deleted,m.deleted_at
 FROM messages m JOIN chats c ON c.id=m.chat_id JOIN business_accounts a ON a.id=c.account_id
 WHERE c.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE
 AND (a.owner_user_id=$2 OR a.customer_user_id=$2 OR EXISTS(
   SELECT 1 FROM invited_customers ic JOIN archive_entitlements e
   ON e.customer_user_id=ic.telegram_user_id AND e.admin_user_id=ic.admin_user_id
   WHERE ic.telegram_user_id=a.customer_user_id AND ic.admin_user_id=a.admin_user_id
     AND ($2=$3 OR ic.admin_user_id=$2) AND e.status='active' AND e.expires_at>NOW()
     AND (e.plan='full' OR c.chat_type='private')
 ))
 ORDER BY m.sent_at ASC LIMIT 10000`,cid,mustUserID(r),mustParseID(a.adminID))
 if err!=nil { http.Error(w,"database error",500); return };defer rows.Close()
 w.Header().Set("Content-Type","text/csv; charset=utf-8")
 w.Header().Set("Content-Disposition",fmt.Sprintf("attachment; filename=whos-chat-%d.csv",cid))
 _,_=w.Write([]byte{0xEF,0xBB,0xBF})
 writer:=csv.NewWriter(w);_ = writer.Write([]string{"Telegram message ID","Отправитель","Направление","Текст","Тип медиа","Имя файла","Отправлено","Изменено","Удалено","Дата удаления"})
 for rows.Next(){var mid int64;var sender,dir,body,kind,file string;var sent time.Time;var edited,deletedAt sql.NullTime;var deleted bool
  if err:=rows.Scan(&mid,&sender,&dir,&body,&kind,&file,&sent,&edited,&deleted,&deletedAt);err!=nil{http.Error(w,"database error",500);return}
  ed:="";if edited.Valid{ed=edited.Time.Format(time.RFC3339)}
  del:="";if deletedAt.Valid{del=deletedAt.Time.Format(time.RFC3339)}
  _=writer.Write([]string{strconv.FormatInt(mid,10),sender,dir,body,kind,file,sent.Format(time.RFC3339),ed,strconv.FormatBool(deleted),del})
 }
 writer.Flush();if err:=writer.Error();err!=nil{return}
}
