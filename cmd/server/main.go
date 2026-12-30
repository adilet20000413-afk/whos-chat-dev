package main

import (
 "context"
 "crypto/subtle"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "path/filepath"
 "io"
 "log"
 "net/http"
 "net/url"
 "os"
 "strconv"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgxpool"
)

type App struct { db *pgxpool.Pool; token, webhookSecret, adminID string }
type TGUser struct { ID int64 `json:"id"`; Username string `json:"username"`; FirstName string `json:"first_name"`; LastName string `json:"last_name"` }
type TGChat struct { ID int64 `json:"id"`; Type string `json:"type"`; Title string `json:"title"`; Username string `json:"username"`; FirstName string `json:"first_name"`; LastName string `json:"last_name"` }
type TGMessage struct {
 MessageID int64 `json:"message_id"`; Date int64 `json:"date"`; Text string `json:"text"`; Caption string `json:"caption"`; Chat TGChat `json:"chat"`; From *TGUser `json:"from"`; BusinessConnectionID string `json:"business_connection_id"`
 Photo []struct{FileID string `json:"file_id"`; TTLSeconds int `json:"ttl_seconds"`} `json:"photo"`
 Video *struct{FileID string `json:"file_id"`; TTLSeconds int `json:"ttl_seconds"`} `json:"video"`
 VideoNote *struct{FileID string `json:"file_id"`} `json:"video_note"`
 Animation *struct{FileID string `json:"file_id"`} `json:"animation"`
 Sticker *struct{FileID string `json:"file_id"`; Emoji string `json:"emoji"`; IsAnimated bool `json:"is_animated"`; IsVideo bool `json:"is_video"`} `json:"sticker"`
 Document *struct{FileID string `json:"file_id"`; FileName string `json:"file_name"`; MimeType string `json:"mime_type"`} `json:"document"`
 Voice *struct{FileID string `json:"file_id"`} `json:"voice"`
 Audio *struct{FileID string `json:"file_id"`; Title string `json:"title"`; Performer string `json:"performer"`} `json:"audio"`
 Location *struct{Latitude float64 `json:"latitude"`; Longitude float64 `json:"longitude"`} `json:"location"`
 Venue *struct{Title string `json:"title"`; Address string `json:"address"`; Location struct{Latitude float64 `json:"latitude"`; Longitude float64 `json:"longitude"`} `json:"location"`} `json:"venue"`
 Contact *struct{PhoneNumber string `json:"phone_number"`; FirstName string `json:"first_name"`; LastName string `json:"last_name"`} `json:"contact"`
}
type BusinessConnection struct { ID string `json:"id"`; User TGUser `json:"user"`; IsEnabled bool `json:"is_enabled"`; Rights struct { CanReply bool `json:"can_reply"`; CanReadMessages bool `json:"can_read_messages"` } `json:"rights"` }
type DeletedBusinessMessages struct { BusinessConnectionID string `json:"business_connection_id"`; Chat TGChat `json:"chat"`; MessageIDs []int64 `json:"message_ids"` }
type Update struct { BusinessConnection *BusinessConnection `json:"business_connection"`; BusinessMessage *TGMessage `json:"business_message"`; EditedBusinessMessage *TGMessage `json:"edited_business_message"`; DeletedBusinessMessages *DeletedBusinessMessages `json:"deleted_business_messages"`; Message *TGMessage `json:"message"` }

func main() {
 ctx:=context.Background(); dsn:=os.Getenv("DATABASE_URL"); if dsn=="" { log.Fatal("DATABASE_URL is required") }
 db,err:=pgxpool.New(ctx,dsn); if err!=nil { log.Fatal(err) }; defer db.Close()
 if err=db.Ping(ctx); err!=nil { log.Fatal(err) }
 token:=os.Getenv("BOT_TOKEN"); secret:=os.Getenv("WEBHOOK_SECRET"); adminID:=os.Getenv("ADMIN_TELEGRAM_ID")
 if token=="" || secret=="" || adminID=="" || adminID=="0" { log.Fatal("BOT_TOKEN, WEBHOOK_SECRET and ADMIN_TELEGRAM_ID are required") }
 migration,err:=os.ReadFile(filepath.Join("migrations","001_init.sql")); if err!=nil { log.Fatalf("read migration: %v",err) }
 if _,err=db.Exec(ctx,string(migration)); err!=nil { log.Fatalf("apply migration: %v",err) }
 ttlMigration,err:=os.ReadFile(filepath.Join("migrations","002_ttl_media.sql")); if err!=nil { log.Fatalf("read TTL migration: %v",err) }; if _,err=db.Exec(ctx,string(ttlMigration)); err!=nil { log.Fatalf("apply TTL migration: %v",err) }
 adminMigration,err:=os.ReadFile(filepath.Join("migrations","003_admin_licenses.sql")); if err!=nil { log.Fatalf("read admin migration: %v",err) }; if _,err=db.Exec(ctx,string(adminMigration)); err!=nil { log.Fatalf("apply admin migration: %v",err) }
 permissionsMigration,err:=os.ReadFile(filepath.Join("migrations","004_admin_chat_permissions.sql")); if err!=nil { log.Fatalf("read permissions migration: %v",err) }; if _,err=db.Exec(ctx,string(permissionsMigration)); err!=nil { log.Fatalf("apply permissions migration: %v",err) }
 historyMigration,err:=os.ReadFile(filepath.Join("migrations","005_message_history.sql")); if err!=nil { log.Fatalf("read history migration: %v",err) }; if _,err=db.Exec(ctx,string(historyMigration)); err!=nil { log.Fatalf("apply history migration: %v",err) }
 a:=&App{db:db,token:token,webhookSecret:secret,adminID:adminID}
 mux:=http.NewServeMux()
 mux.HandleFunc("/health",func(w http.ResponseWriter,r *http.Request){writeJSON(w,200,map[string]any{"ok":true,"service":"whos-chat"})})
 mux.HandleFunc("/telegram/webhook",a.webhook)
 mux.HandleFunc("/api/me",a.me)
 mux.HandleFunc("/api/admins",a.admins)
 mux.HandleFunc("/api/customers",a.customers)
 mux.HandleFunc("/api/accounts",a.accounts)
 mux.HandleFunc("/api/chats",a.chats)
 mux.HandleFunc("/api/messages",a.messages)
 mux.HandleFunc("/api/media",a.media)
 mux.HandleFunc("/api/history",a.history)
 mux.HandleFunc("/api/archive",a.archive)
 mux.HandleFunc("/api/export",a.exportChat)
 mux.Handle("/",http.FileServer(http.Dir("web")))
 port:=os.Getenv("PORT"); if port=="" {port="8080"}
 srv:=&http.Server{Addr:":"+port,Handler:securityHeaders(mux),ReadHeaderTimeout:5*time.Second,IdleTimeout:60*time.Second}
 log.Printf("WHO'S CHAT listening on :%s",port); log.Fatal(srv.ListenAndServe())
}
func securityHeaders(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("X-Frame-Options","SAMEORIGIN");next.ServeHTTP(w,r)})}
func writeJSON(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func (a *App) webhook(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {http.Error(w,"method not allowed",405);return}
 if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token")),[]byte(a.webhookSecret))!=1 {http.Error(w,"unauthorized",401);return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<20); defer r.Body.Close(); raw,err:=io.ReadAll(r.Body);if err!=nil{http.Error(w,"invalid body",400);return}
 var u Update;if json.Unmarshal(raw,&u)!=nil{http.Error(w,"invalid json",400);return}
 ctx:=r.Context()
 if u.BusinessConnection!=nil {if err:=a.saveConnection(ctx,*u.BusinessConnection);err!=nil{log.Printf("save connection: %v",err);http.Error(w,"database error",500);return}}
 if u.Message!=nil {a.handleOwnerCommand(ctx,*u.Message)}
 if u.BusinessMessage!=nil {if err:=a.saveBusinessMessage(ctx,*u.BusinessMessage,false);err!=nil&&!errors.Is(err,pgx.ErrNoRows){log.Printf("save business message: %v",err);http.Error(w,"database error",500);return}}
 if u.EditedBusinessMessage!=nil {if err:=a.saveBusinessMessage(ctx,*u.EditedBusinessMessage,true);err!=nil&&!errors.Is(err,pgx.ErrNoRows){log.Printf("save edited message: %v",err);http.Error(w,"database error",500);return}}
 if u.DeletedBusinessMessages!=nil {if err:=a.markDeleted(ctx,*u.DeletedBusinessMessages);err!=nil&&!errors.Is(err,pgx.ErrNoRows){log.Printf("mark deleted: %v",err);http.Error(w,"database error",500);return}}
 writeJSON(w,200,map[string]bool{"ok":true})
}
func (a *App) saveConnection(ctx context.Context,c BusinessConnection)error{
 tx,err:=a.db.Begin(ctx); if err!=nil{return err}; defer tx.Rollback(ctx)
 // Serialize connection creation so simultaneous updates cannot exceed the three-account cap.
 if _,err=tx.Exec(ctx,`SELECT pg_advisory_xact_lock(731904221)`); err!=nil{return err}
 var exists bool
 if err=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM business_accounts WHERE connection_id=$1)`,c.ID).Scan(&exists); err!=nil{return err}
 if !exists {
  var count int
  if err=tx.QueryRow(ctx,`SELECT COUNT(*) FROM business_accounts WHERE owner_user_id=$1 AND is_enabled=TRUE`,c.User.ID).Scan(&count); err!=nil{return err}
  if count>=3 { return errors.New("a customer may link at most three Business accounts") }
 }
 _,err=tx.Exec(ctx,`INSERT INTO business_accounts(connection_id,owner_user_id,owner_username,owner_first_name,is_enabled,can_read_messages,can_reply,sharing_enabled)
 VALUES($1,$2,$3,$4,$5,$6,$7,FALSE)
 ON CONFLICT(connection_id) DO UPDATE SET owner_user_id=EXCLUDED.owner_user_id,owner_username=EXCLUDED.owner_username,owner_first_name=EXCLUDED.owner_first_name,is_enabled=EXCLUDED.is_enabled,can_read_messages=EXCLUDED.can_read_messages,can_reply=EXCLUDED.can_reply,sharing_enabled=CASE WHEN EXCLUDED.is_enabled THEN business_accounts.sharing_enabled ELSE FALSE END,updated_at=NOW()`,
 c.ID,c.User.ID,c.User.Username,c.User.FirstName,c.IsEnabled,c.Rights.CanReadMessages,c.Rights.CanReply)
 if err!=nil{return err}; return tx.Commit(ctx)
}
func (a *App) handleOwnerCommand(ctx context.Context,m TGMessage){
 if m.From==nil || m.Chat.Type!="private" || a.token=="" {return}
 cmd:=strings.Fields(m.Text);if len(cmd)==0{return}
 switch strings.ToLower(strings.Split(cmd[0],"@")[0]){
 case "/share":
  tag,_:=a.db.Exec(ctx,`UPDATE business_accounts SET sharing_enabled=TRUE,updated_at=NOW(),assigned_admin_license_id=COALESCE(assigned_admin_license_id,(SELECT admin_license_id FROM customer_assignments WHERE customer_user_id=$1)) WHERE owner_user_id=$1 AND is_enabled=TRUE AND can_read_messages=TRUE`,m.From.ID)
  if tag.RowsAffected()>0 {a.sendTelegram(m.Chat.ID,"Макулдук кабыл алынды: сизге таандык туташкан жана билдирүүлөрдү окууга уруксаты бар Business аккаунттардын чаттары гана архивделет. Токтотуу үчүн /stop_share жазыңыз.")} else {a.sendTelegram(m.Chat.ID,"Адегенде Telegram Business'те ботту туташтырып, билдирүүлөрдү окууга уруксат бериңиз.")}
 case "/stop_share":
  _,_ = a.db.Exec(ctx,`UPDATE business_accounts SET sharing_enabled=FALSE,updated_at=NOW() WHERE owner_user_id=$1`,m.From.ID)
  a.sendTelegram(m.Chat.ID,"Бөлүшүү токтотулду. Жаңы билдирүүлөр мындан ары сакталбайт.")
 case "/start":
  if len(cmd)>1 && strings.HasPrefix(cmd[1],"admin_") { a.inviteStart(ctx,m.Chat.ID,m.From.ID,strings.TrimPrefix(cmd[1],"admin_")); return }
  a.sendTelegram(m.Chat.ID,"WHO'S CHAT\nПодключите бота в настройках Telegram Business. Для разрешения архивирования отправьте /share. Для остановки отправьте /stop_share.")
 }
}
func (a *App) sendTelegram(chatID int64,text string){b,_:=json.Marshal(map[string]any{"chat_id":chatID,"text":text});req,err:=http.NewRequest("POST","https://api.telegram.org/bot"+a.token+"/sendMessage",strings.NewReader(string(b)));if err!=nil{return};req.Header.Set("Content-Type","application/json");c:=&http.Client{Timeout:8*time.Second};resp,err:=c.Do(req);if err==nil{resp.Body.Close()}}
func (a *App) saveBusinessMessage(ctx context.Context,m TGMessage,edited bool)error{
 var accountID,ownerID int64
 err:=a.db.QueryRow(ctx,`SELECT id,owner_user_id FROM business_accounts WHERE connection_id=$1 AND is_enabled=TRUE AND sharing_enabled=TRUE AND can_read_messages=TRUE`,m.BusinessConnectionID).Scan(&accountID,&ownerID)
 if err!=nil{return err}
 title:=strings.TrimSpace(m.Chat.Title);if title==""{title=strings.TrimSpace(m.Chat.FirstName+" "+m.Chat.LastName)}
 body:=m.Text;if body==""{body=m.Caption};kind,file:="",""
 // Preserve Telegram's original media type so the Mini App can render it appropriately.
 if len(m.Photo)>0{kind="photo";file=m.Photo[len(m.Photo)-1].FileID}
 if m.Video!=nil{kind="video";file=m.Video.FileID}
 if m.VideoNote!=nil{kind="video_note";file=m.VideoNote.FileID}
 if m.Animation!=nil{kind="animation";file=m.Animation.FileID}
 if m.Sticker!=nil{kind="sticker";if m.Sticker.IsVideo{kind="sticker_video"}else if m.Sticker.IsAnimated{kind="sticker_animated"};file=m.Sticker.FileID;if body==""{body=m.Sticker.Emoji}}
 if m.Document!=nil{kind="document";file=m.Document.FileID;if body==""{body=m.Document.FileName}}
 if m.Voice!=nil{kind="voice";file=m.Voice.FileID}
 if m.Audio!=nil{kind="audio";file=m.Audio.FileID;if body==""{body=strings.TrimSpace(m.Audio.Performer+" — "+m.Audio.Title)}}
 if m.Location!=nil{kind="location";body=fmt.Sprintf("📍 %.6f, %.6f",m.Location.Latitude,m.Location.Longitude)}
 if m.Venue!=nil{kind="venue";body="📍 "+m.Venue.Title+" — "+m.Venue.Address}
 if m.Contact!=nil{kind="contact";body="👤 "+strings.TrimSpace(m.Contact.FirstName+" "+m.Contact.LastName)+" "+m.Contact.PhoneNumber}
 var chatID int64
 err=a.db.QueryRow(ctx,`INSERT INTO chats(account_id,telegram_chat_id,chat_type,title,username,last_message_text,last_message_at) VALUES($1,$2,$3,$4,$5,$6,to_timestamp($7)) ON CONFLICT(account_id,telegram_chat_id) DO UPDATE SET chat_type=EXCLUDED.chat_type,title=EXCLUDED.title,username=EXCLUDED.username,last_message_text=EXCLUDED.last_message_text,last_message_at=EXCLUDED.last_message_at RETURNING id`,accountID,m.Chat.ID,m.Chat.Type,title,m.Chat.Username,body,m.Date).Scan(&chatID);if err!=nil{return err}
 var senderID any;sender:="";direction:="incoming"
 if m.From!=nil{senderID=m.From.ID;sender=strings.TrimSpace(m.From.FirstName+" "+m.From.LastName);if sender==""{sender=m.From.Username};if m.From.ID==ownerID{direction="outgoing"}}
 var editedAt any;if edited{editedAt=time.Now()}
 if edited { _,err=a.db.Exec(ctx,`INSERT INTO message_history(message_id,event_type,old_text,new_text) SELECT id,'edited',text,$1 FROM messages WHERE account_id=$2 AND chat_id=$3 AND telegram_message_id=$4 AND (text<>$1 OR media_kind<>$5 OR media_file_id<>$6)`,body,accountID,chatID,m.MessageID,kind,file); if err!=nil{return err} }
 _,err=a.db.Exec(ctx,`INSERT INTO messages(account_id,chat_id,telegram_message_id,sender_user_id,sender_name,direction,text,media_kind,media_file_id,sent_at,edited_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,to_timestamp($10),$11) ON CONFLICT(account_id,chat_id,telegram_message_id) DO UPDATE SET text=EXCLUDED.text,media_kind=EXCLUDED.media_kind,media_file_id=EXCLUDED.media_file_id,edited_at=NOW()`,accountID,chatID,m.MessageID,senderID,sender,direction,body,kind,file,m.Date,editedAt)
 if err != nil { return err }
 // Experimental: archive only TTL metadata and media that Telegram exposes
 // through the official Bot API. The public Bot API does not document
 // ttl_seconds on PhotoSize/Video, so this branch may never receive it.
 if m.From != nil && m.From.ID == ownerID {
  ttlSeconds := 0
  if m.Video != nil && m.Video.TTLSeconds > 0 { ttlSeconds = m.Video.TTLSeconds }
  if len(m.Photo) > 0 {
   p := m.Photo[len(m.Photo)-1]
   if p.TTLSeconds > 0 { ttlSeconds = p.TTLSeconds }
  }
  if ttlSeconds > 0 && file != "" && (kind == "photo" || kind == "video") {
   if e := archiveAvailableTTLMedia(ctx,a.db,a.token,accountID,ownerID,m.Chat.ID,m.MessageID,kind,file,ttlSeconds,time.Unix(m.Date,0)); e != nil {
    log.Printf("TTL media archive unavailable for message %d: %v",m.MessageID,e)
   }
  }
 }
 return nil
}
func (a *App) markDeleted(ctx context.Context,d DeletedBusinessMessages)error{
 var accountID int64;err:=a.db.QueryRow(ctx,`SELECT id FROM business_accounts WHERE connection_id=$1 AND sharing_enabled=TRUE AND is_enabled=TRUE AND can_read_messages=TRUE`,d.BusinessConnectionID).Scan(&accountID);if err!=nil{return err}
 _,err=a.db.Exec(ctx,`INSERT INTO message_history(message_id,event_type,old_text,new_text) SELECT m.id,'deleted',m.text,'[удалено]' FROM messages m JOIN chats c ON c.id=m.chat_id WHERE m.account_id=$1 AND c.telegram_chat_id=$2 AND m.telegram_message_id=ANY($3)`,accountID,d.Chat.ID,d.MessageIDs);if err!=nil{return err}
 _,err=a.db.Exec(ctx,`UPDATE messages m SET text=CASE WHEN text='' THEN '[удалено]' ELSE text||' [удалено]' END,edited_at=NOW() FROM chats c WHERE m.chat_id=c.id AND c.account_id=$1 AND c.telegram_chat_id=$2 AND m.telegram_message_id=ANY($3)`,accountID,d.Chat.ID,d.MessageIDs);return err
}
func (a *App) authorize(w http.ResponseWriter,r *http.Request)bool{ _,_,ok:=a.authUser(w,r);return ok }
func (a *App) accounts(w http.ResponseWriter,r *http.Request){uid,role,ok:=a.authUser(w,r);if !ok{return};var rows pgx.Rows;var err error;if role=="owner"{rows,err=a.db.Query(r.Context(),`SELECT id,owner_user_id,owner_username,owner_first_name,is_enabled,can_read_messages,sharing_enabled FROM business_accounts ORDER BY connected_at DESC`)}else{rows,err=a.db.Query(r.Context(),`SELECT a.id,a.owner_user_id,a.owner_username,a.owner_first_name,a.is_enabled,a.can_read_messages,a.sharing_enabled FROM business_accounts a JOIN admin_licenses l ON l.id=a.assigned_admin_license_id WHERE l.telegram_user_id=$1 AND l.status='active' AND l.expires_at>NOW() ORDER BY a.connected_at DESC`,uid)};if err!=nil{http.Error(w,"database error",500);return};defer rows.Close();out:=[]map[string]any{};for rows.Next(){var id,owner int64;var username,first string;var enabled,canRead,sharing bool;if rows.Scan(&id,&owner,&username,&first,&enabled,&canRead,&sharing)==nil{out=append(out,map[string]any{"id":id,"owner_id":owner,"username":username,"first_name":first,"enabled":enabled,"can_read_messages":canRead,"sharing":sharing})}};writeJSON(w,200,out)}
func (a *App) chats(w http.ResponseWriter,r *http.Request){uid,role,ok:=a.authUser(w,r);if !ok{return};aid,err:=strconv.ParseInt(r.URL.Query().Get("account_id"),10,64);if err!=nil{http.Error(w,"invalid account_id",400);return};if !a.accountAllowed(r.Context(),uid,role,aid){http.Error(w,"forbidden",403);return};rows,err:=a.db.Query(r.Context(),`SELECT c.id,c.telegram_chat_id,c.chat_type,c.title,c.username,c.last_message_text,c.last_message_at FROM chats c JOIN business_accounts a ON a.id=c.account_id LEFT JOIN admin_licenses l ON l.id=a.assigned_admin_license_id WHERE c.account_id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE AND ($2='owner' OR (c.chat_type='private' AND l.allow_private_chats=TRUE) OR (c.chat_type IN ('group','supergroup','channel') AND l.allow_groups_channels=TRUE)) ORDER BY c.last_message_at DESC NULLS LAST LIMIT 300`,aid,role);if err!=nil{http.Error(w,"database error",500);return};defer rows.Close();out:=[]map[string]any{};for rows.Next(){var id,tid int64;var typ,title,user,last string;var at sql.NullTime;if rows.Scan(&id,&tid,&typ,&title,&user,&last,&at)==nil{var ts any;if at.Valid{ts=at.Time};out=append(out,map[string]any{"id":id,"telegram_chat_id":tid,"type":typ,"title":title,"username":user,"last_message_text":last,"last_at":ts})}};writeJSON(w,200,out)}
func (a *App) messages(w http.ResponseWriter,r *http.Request){uid,role,ok:=a.authUser(w,r);if !ok{return};cid,err:=strconv.ParseInt(r.URL.Query().Get("chat_id"),10,64);if err!=nil{http.Error(w,"invalid chat_id",400);return};var accountID int64;if e:=a.db.QueryRow(r.Context(),`SELECT account_id FROM chats WHERE id=$1`,cid).Scan(&accountID);e!=nil||!a.accountAllowed(r.Context(),uid,role,accountID)||!a.chatAllowed(r.Context(),uid,role,cid){http.Error(w,"forbidden",403);return};rows,err:=a.db.Query(r.Context(),`SELECT m.id,m.telegram_message_id,m.sender_name,m.direction,m.text,m.media_kind,m.sent_at,COALESCE(t.ttl_seconds,0),COALESCE(t.media_bytes IS NOT NULL,FALSE) FROM messages m JOIN chats c ON c.id=m.chat_id JOIN business_accounts a ON a.id=c.account_id LEFT JOIN ttl_media_events t ON t.account_id=m.account_id AND t.chat_id=c.telegram_chat_id AND t.telegram_message_id=m.telegram_message_id WHERE c.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE ORDER BY m.sent_at ASC LIMIT 1000`,cid);if err!=nil{http.Error(w,"database error",500);return};defer rows.Close();out:=[]map[string]any{};for rows.Next(){var id,mid int64;var sender,dir,body,media string;var at time.Time;var ttl int;var archived bool;if rows.Scan(&id,&mid,&sender,&dir,&body,&media,&at,&ttl,&archived)==nil{out=append(out,map[string]any{"id":id,"telegram_message_id":mid,"sender":sender,"direction":dir,"text":body,"media_kind":media,"sent_at":at,"ttl_seconds":ttl,"ttl_archived":archived})}};writeJSON(w,200,out)}
func (a *App) media(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet {http.Error(w,"method not allowed",405);return}
 uid,role,ok:=a.authUser(w,r);if !ok{return}
 if a.token==""{http.Error(w,"bot token missing",503);return}
 mid,err:=strconv.ParseInt(r.URL.Query().Get("message_id"),10,64);if err!=nil{http.Error(w,"invalid message_id",400);return};var accountID,chatID int64;if e:=a.db.QueryRow(r.Context(),`SELECT account_id,chat_id FROM messages WHERE id=$1`,mid).Scan(&accountID,&chatID);e!=nil||!a.accountAllowed(r.Context(),uid,role,accountID)||!a.chatAllowed(r.Context(),uid,role,chatID){http.Error(w,"forbidden",403);return}
 // Prefer the archived TTL bytes. They remain available after Telegram's
 // original self-destruct timer expires. Fall back to the regular Bot API file.
 var archived []byte
 var archivedMime string
 err=a.db.QueryRow(r.Context(),`SELECT t.media_bytes,t.mime_type
 FROM ttl_media_events t
 JOIN chats c ON c.telegram_chat_id=t.chat_id AND c.account_id=t.account_id
 JOIN messages m ON m.chat_id=c.id AND m.telegram_message_id=t.telegram_message_id
 JOIN business_accounts a ON a.id=t.account_id
 WHERE m.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE
   AND a.can_read_messages=TRUE AND t.media_bytes IS NOT NULL
 LIMIT 1`,mid).Scan(&archived,&archivedMime)
 if err==nil && len(archived)>0 {
  if archivedMime=="" { archivedMime=http.DetectContentType(archived) }
  w.Header().Set("Content-Type",archivedMime)
  w.Header().Set("Cache-Control","private, no-store")
  w.Header().Set("Content-Length",strconv.Itoa(len(archived)))
  _,_=w.Write(archived)
  return
 }
 var fileID string
 err=a.db.QueryRow(r.Context(),`SELECT m.media_file_id FROM messages m JOIN chats c ON c.id=m.chat_id JOIN business_accounts a ON a.id=c.account_id WHERE m.id=$1 AND a.sharing_enabled=TRUE AND a.is_enabled=TRUE AND a.can_read_messages=TRUE AND m.media_file_id<>''`,mid).Scan(&fileID)
 if err!=nil{http.Error(w,"media not found",404);return}
 client:=&http.Client{Timeout:20*time.Second}
 apiURL:="https://api.telegram.org/bot"+a.token+"/getFile?file_id="+url.QueryEscape(fileID)
 resp,err:=client.Get(apiURL);if err!=nil{http.Error(w,"telegram unavailable",502);return};defer resp.Body.Close()
 var payload struct{OK bool `json:"ok"`;Result struct{FilePath string `json:"file_path"`} `json:"result"`}
 if resp.StatusCode!=http.StatusOK||json.NewDecoder(resp.Body).Decode(&payload)!=nil||!payload.OK||payload.Result.FilePath==""{http.Error(w,"telegram file unavailable",502);return}
 fileURL:="https://api.telegram.org/file/bot"+a.token+"/"+payload.Result.FilePath
 fr,err:=client.Get(fileURL);if err!=nil{http.Error(w,"telegram download failed",502);return};defer fr.Body.Close()
 if fr.StatusCode!=200{http.Error(w,"telegram download failed",502);return}
 data,err:=io.ReadAll(io.LimitReader(fr.Body,(20<<20)+1));if err!=nil{http.Error(w,"telegram download failed",502);return}
 if len(data)>20<<20 {http.Error(w,"media exceeds Telegram Bot API download limit",413);return}
 ct:=fr.Header.Get("Content-Type");if ct==""{ct="application/octet-stream"};w.Header().Set("Content-Type",ct);w.Header().Set("Cache-Control","private, max-age=300");w.Header().Set("Content-Length",strconv.Itoa(len(data)))
 _,_=w.Write(data)
}
