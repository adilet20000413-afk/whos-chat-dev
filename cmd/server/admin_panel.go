package main

import (
 "encoding/json"
 "errors"
 "fmt"
 "log"
 "net/http"
 "os"
 "strconv"
 "strings"
 "time"
 "github.com/jackc/pgx/v5"
)

func (a *App) adminPanel(w http.ResponseWriter, r *http.Request) {
 if r.Method != http.MethodGet && r.Method != http.MethodPost && r.Method != http.MethodDelete {
  http.Error(w,"method not allowed",http.StatusMethodNotAllowed); return
 }
 if !a.authorize(w,r) { return }
 uid:=mustUserID(r)
 isRoot:=uid==mustParseID(a.adminID)
 switch r.URL.Path {
 case "/api/admin/overview":
  if r.Method!=http.MethodGet {http.Error(w,"method not allowed",405);return}
  if isRoot {
   var ownerToken string
   _ = a.db.QueryRow(r.Context(), `SELECT token FROM admin_invites WHERE admin_user_id=$1 AND is_active=TRUE AND uses<max_uses AND (expires_at IS NULL OR expires_at>NOW()) ORDER BY created_at DESC LIMIT 1`, uid).Scan(&ownerToken)
   ownerRows, ownerErr := a.db.Query(r.Context(), `SELECT c.telegram_user_id,c.username,c.first_name,c.created_at,COALESCE(e.status,'pending'),e.expires_at FROM invited_customers c LEFT JOIN LATERAL (SELECT status,expires_at FROM archive_entitlements WHERE customer_user_id=c.telegram_user_id AND admin_user_id=c.admin_user_id ORDER BY created_at DESC LIMIT 1) e ON TRUE WHERE c.admin_user_id=$1 ORDER BY c.created_at DESC`, uid)
   if ownerErr != nil { http.Error(w,"database error",500); return }
   ownerCustomers := []map[string]any{}
   for ownerRows.Next() { var id int64; var uname,first,status string; var created time.Time; var expires *time.Time; if ownerRows.Scan(&id,&uname,&first,&created,&status,&expires)==nil { ownerCustomers=append(ownerCustomers,map[string]any{"telegram_user_id":id,"username":uname,"first_name":first,"created_at":created,"status":status,"expires_at":expires}) } }
   ownerRows.Close()
   rows,err:=a.db.Query(r.Context(),`
    SELECT s.telegram_user_id,s.username,s.first_name,s.is_active,s.license_expires_at,
           s.customer_limit,COUNT(DISTINCT c.telegram_user_id),
           COALESCE(inv.token,'')
    FROM service_admins s
    LEFT JOIN invited_customers c ON c.admin_user_id=s.telegram_user_id
    LEFT JOIN LATERAL (
      SELECT token FROM admin_invites
      WHERE admin_user_id=s.telegram_user_id AND s.telegram_user_id<>$1 AND is_active=TRUE
      ORDER BY created_at DESC LIMIT 1
    ) inv ON TRUE
    WHERE s.telegram_user_id<>$1
    GROUP BY s.telegram_user_id,inv.token
    ORDER BY s.created_at DESC`,uid)
   if err!=nil {http.Error(w,"database error",500);return}; defer rows.Close()
   username,_:=a.botUsername(r.Context())
   admins:=[]map[string]any{}
   for rows.Next(){
    var id int64;var uname,first,token string;var active bool;var expiry *time.Time;var limit,customers int
    if rows.Scan(&id,&uname,&first,&active,&expiry,&limit,&customers,&token)==nil {
     link:=""
     if username!=""&&token!="" {link="https://t.me/"+username+"?start="+token}
     admins=append(admins,map[string]any{"telegram_user_id":id,"username":uname,"first_name":first,"active":active,"license_expires_at":expiry,"customer_limit":limit,"customers":customers,"invite_link":link})
    }
   }
   username,_=a.botUsername(r.Context()); ownerLink:=""; if username!="" && ownerToken!="" { ownerLink="https://t.me/"+username+"?start="+ownerToken }
   writeJSON(w,200,map[string]any{"role":"root","admin_count":len(admins),"admins":admins,"owner_invite_link":ownerLink,"owner_customer_count":len(ownerCustomers),"owner_customers":ownerCustomers});return
  }
  var active bool
  err:=a.db.QueryRow(r.Context(),`SELECT is_active AND license_expires_at>NOW() FROM service_admins WHERE telegram_user_id=$1`,uid).Scan(&active)
  if err!=nil {http.Error(w,"admin not found",403);return}
  var token string
  _=a.db.QueryRow(r.Context(),`SELECT token FROM admin_invites WHERE admin_user_id=$1 AND is_active=TRUE AND uses<max_uses AND (expires_at IS NULL OR expires_at>NOW()) ORDER BY created_at DESC LIMIT 1`,uid).Scan(&token)
  username,_:=a.botUsername(r.Context());link:=""
  if username!=""&&token!="" {link="https://t.me/"+username+"?start="+token}
  rows,err:=a.db.Query(r.Context(),`SELECT c.telegram_user_id,c.username,c.first_name,c.created_at,COALESCE(e.plan,''),COALESCE(e.status,'pending'),e.expires_at FROM invited_customers c LEFT JOIN LATERAL (SELECT plan,status,expires_at FROM archive_entitlements WHERE customer_user_id=c.telegram_user_id AND admin_user_id=c.admin_user_id ORDER BY created_at DESC LIMIT 1) e ON TRUE WHERE c.admin_user_id=$1 ORDER BY c.created_at DESC`,uid)
  if err!=nil {http.Error(w,"database error",500);return};defer rows.Close()
  customers:=[]map[string]any{}
  for rows.Next(){var id int64;var uname,first,plan,status string;var created time.Time;var expires *time.Time
   if rows.Scan(&id,&uname,&first,&created,&plan,&status,&expires)==nil {customers=append(customers,map[string]any{"telegram_user_id":id,"username":uname,"first_name":first,"created_at":created,"plan":plan,"status":status,"expires_at":expires})}
  }
  writeJSON(w,200,map[string]any{"role":"admin","license_active":active,"invite_link":link,"customer_count":len(customers),"customers":customers});return

 case "/api/admin/customers":
  if r.Method != http.MethodPost { http.Error(w,"method not allowed",405); return }
  var in struct { TelegramUserID int64 `json:"telegram_user_id"`; Months int `json:"months"` }
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in)!=nil || in.TelegramUserID<=0 || (in.Months!=1 && in.Months!=2 && in.Months!=3) {
   http.Error(w,"Telegram ID жана мөөнөт 1, 2 же 3 ай болушу керек",400); return
  }
  if in.TelegramUserID==uid { http.Error(w,"Өзүңүздү кардар катары кошууга болбойт",400); return }
  tx,err:=a.db.Begin(r.Context()); if err!=nil { http.Error(w,"database error",500); return }; defer tx.Rollback(r.Context())
  var adminID int64
  if isRoot { adminID=uid } else {
   err=tx.QueryRow(r.Context(),`SELECT telegram_user_id FROM service_admins WHERE telegram_user_id=$1 AND is_active=TRUE AND license_expires_at>NOW() FOR UPDATE`,uid).Scan(&adminID)
   if errors.Is(err,pgx.ErrNoRows) { http.Error(w,"Администратордук лицензия активдүү эмес",403); return }
   if err!=nil { http.Error(w,"database error",500); return }
  }
  var existingAdmin int64
  err=tx.QueryRow(r.Context(),`SELECT admin_user_id FROM invited_customers WHERE telegram_user_id=$1 FOR UPDATE`,in.TelegramUserID).Scan(&existingAdmin)
  isNew:=errors.Is(err,pgx.ErrNoRows)
  if err!=nil && !isNew { http.Error(w,"database error",500); return }
  if !isNew && existingAdmin!=adminID { http.Error(w,"Бул Telegram ID башка администраторго катталган",409); return }
  if isNew && !isRoot {
   var used,limit int
   if err=tx.QueryRow(r.Context(),`SELECT COUNT(*),MAX(customer_limit) FROM invited_customers c JOIN service_admins s ON s.telegram_user_id=c.admin_user_id WHERE c.admin_user_id=$1 GROUP BY s.customer_limit`,adminID).Scan(&used,&limit); errors.Is(err,pgx.ErrNoRows) { used=0; if err=tx.QueryRow(r.Context(),`SELECT customer_limit FROM service_admins WHERE telegram_user_id=$1`,adminID).Scan(&limit); err!=nil { http.Error(w,"database error",500); return } } else if err!=nil { http.Error(w,"database error",500); return }
   if used>=limit { http.Error(w,"Кардар кошуу лимити толгон",409); return }
  }
  if isNew {
   _,err=tx.Exec(r.Context(),`INSERT INTO invited_customers(telegram_user_id,admin_user_id,username,first_name) VALUES($1,$2,'','Кардар')`,in.TelegramUserID,adminID)
   if err!=nil { http.Error(w,"Кардарды каттоо ишке ашкан жок",500); return }
  }
  var expires time.Time
  err=tx.QueryRow(r.Context(),`
   INSERT INTO archive_entitlements(admin_user_id,customer_user_id,plan,status,amount_som,approved_at,approved_by,expires_at)
   VALUES($1,$2,'private','active',0,NOW(),$3,NOW()+make_interval(months => $4))
   ON CONFLICT(admin_user_id,customer_user_id) DO UPDATE SET
    plan='private',status='active',amount_som=0,approved_at=NOW(),approved_by=EXCLUDED.approved_by,
    expires_at=GREATEST(COALESCE(archive_entitlements.expires_at,NOW()),NOW())+make_interval(months => $4)
   RETURNING expires_at`,adminID,in.TelegramUserID,uid,in.Months).Scan(&expires)
  if err!=nil { http.Error(w,"Архив укугун активдештирүүдө ката кетти",500); return }
  if err=tx.Commit(r.Context()); err!=nil { http.Error(w,"database commit failed",500); return }
  if miniURL:=strings.TrimSpace(os.Getenv("MINI_APP_URL")); strings.HasPrefix(miniURL,"https://") {
    if err:=setPersonalMiniAppMenu(a.token,miniURL,in.TelegramUserID); err!=nil { log.Printf("set customer Mini App menu: %v",err) }
   }
   a.sendTelegram(in.TelegramUserID,fmt.Sprintf("✅ WHO'S CHAT архивине кирүү укугуңуз %d айга активдешти. Мөөнөтү: %s. Эми @WhosChatBot ботун Telegram Business аккаунтуңузга кошуп, уруксаттарды бериңиз.",in.Months,expires.Format("02.01.2006")))
  writeJSON(w,200,map[string]any{"ok":true,"telegram_user_id":in.TelegramUserID,"months":in.Months,"expires_at":expires,"admin_user_id":adminID}); return
 case "/api/admin/noalibi-users":
  if !isRoot { http.Error(w,"forbidden",403); return }
  if a.noalibi == nil { http.Error(w,"NO ALIBI is not initialized",503); return }
  if r.Method == http.MethodGet {
   users,err:=a.noalibi.ListSubscribersForAdmin(r.Context(),r.URL.Query().Get("q"))
   if err!=nil { http.Error(w,"NO ALIBI users could not be loaded",500); return }
   writeJSON(w,200,map[string]any{"users":users,"count":len(users)}); return
  }
  if r.Method == http.MethodPost {
   var in struct { TelegramUserID int64 `json:"telegram_user_id"`; Days int `json:"days"` }
   if json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in)!=nil || in.TelegramUserID<=0 || (in.Days!=7 && in.Days!=14 && in.Days!=21 && in.Days!=30) {
    http.Error(w,"Выберите срок: 7, 14, 21 или 30 дней",400); return
   }
   expires,err:=a.noalibi.GrantSubscriberSubscription(r.Context(),in.TelegramUserID,in.Days)
   if errors.Is(err,pgx.ErrNoRows) { http.Error(w,"Этот пользователь ещё не запускал NO ALIBI. Сначала нажмите /start.",404); return }
   if err!=nil { http.Error(w,"Не удалось активировать подписку NO ALIBI",500); return }
   a.sendTelegram(in.TelegramUserID,fmt.Sprintf("✅ Подписка NO ALIBI активирована на %d дней. Доступ до: %s",in.Days,expires.Format("02.01.2006")))
   if err:=a.noalibi.NotifySubscriberArchive(r.Context(),in.TelegramUserID); err!=nil { log.Printf("restore locked NO ALIBI archive for %d: %v",in.TelegramUserID,err) }
   writeJSON(w,200,map[string]any{"ok":true,"telegram_user_id":in.TelegramUserID,"days":in.Days,"subscription_until":expires}); return
  }
  http.Error(w,"method not allowed",405); return
 case "/api/admin/owner-invite":
  if !isRoot { http.Error(w,"forbidden",403); return }
  if r.Method != http.MethodPost { http.Error(w,"method not allowed",405); return }
  var in struct { Months int `json:"months"` }
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in)!=nil || (in.Months!=1 && in.Months!=2 && in.Months!=3) { http.Error(w,"Архив мөөнөтү 1, 2 же 3 ай болушу керек",400); return }
  token,err:=randomInviteToken(); if err!=nil { http.Error(w,"invite generation failed",500); return }
  tx,err:=a.db.Begin(r.Context()); if err!=nil { http.Error(w,"database error",500); return }; defer tx.Rollback(r.Context())
  _,err=tx.Exec(r.Context(),`UPDATE admin_invites SET is_active=FALSE WHERE admin_user_id=$1 AND is_active=TRUE`,uid)
  if err==nil { _,err=tx.Exec(r.Context(),`INSERT INTO admin_invites(token,admin_user_id,max_uses,uses,expires_at,is_active,plan,duration_months) VALUES($1,$2,2147483647,0,NULL,TRUE,'private',$3)`,token,uid,in.Months) }
  if err!=nil { http.Error(w,"owner invite creation failed",500); return }; if err=tx.Commit(r.Context()); err!=nil { http.Error(w,"database error",500); return }
  username,err:=a.botUsername(r.Context()); if err!=nil { http.Error(w,"bot username unavailable",502); return }
  link:="https://t.me/"+username+"?start="+token
  writeJSON(w,200,map[string]any{"ok":true,"invite_link":link,"months":in.Months,"customer_limit":"unlimited"}); return
 case "/api/admin/admins":
  if !isRoot {http.Error(w,"forbidden",403);return}
  if r.Method==http.MethodPost {
   var in struct { TelegramUserID int64 `json:"telegram_user_id"`; CustomerLimit int `json:"customer_limit"`; Months int `json:"months"` }
   if json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in)!=nil || in.TelegramUserID<=0 || in.CustomerLimit<1 || in.CustomerLimit>10 || (in.Months!=1&&in.Months!=2&&in.Months!=3) {
    http.Error(w,"Telegram ID, кардар саны (1-10) жана мөөнөт (1-3 ай) туура эмес",400);return
   }
   token,err:=randomInviteToken();if err!=nil {http.Error(w,"invite generation failed",500);return}
   tx,err:=a.db.Begin(r.Context());if err!=nil {http.Error(w,"database error",500);return};defer tx.Rollback(r.Context())
   _,err=tx.Exec(r.Context(),`INSERT INTO service_admins(telegram_user_id,is_active,license_expires_at,license_paid_at,license_amount_som,customer_limit)
    VALUES($1,TRUE,NOW()+INTERVAL '1 year',NOW(),5000,$2)
    ON CONFLICT(telegram_user_id) DO UPDATE SET is_active=TRUE,license_expires_at=NOW()+INTERVAL '1 year',license_paid_at=NOW(),license_amount_som=5000,customer_limit=EXCLUDED.customer_limit`,in.TelegramUserID,in.CustomerLimit)
   if err!=nil {http.Error(w,"admin save failed",500);return}
   _,err=tx.Exec(r.Context(),`UPDATE admin_invites SET is_active=FALSE WHERE admin_user_id=$1 AND is_active=TRUE`,in.TelegramUserID)
   if err==nil {
    _,err=tx.Exec(r.Context(),`INSERT INTO admin_invites(token,admin_user_id,max_uses,uses,expires_at,is_active,plan,duration_months)
      VALUES($1,$2,$3,0,NOW()+INTERVAL '1 year',TRUE,'private',$4)`,token,in.TelegramUserID,in.CustomerLimit,in.Months)
   }
   if err!=nil {http.Error(w,"invite creation failed",500);return}
   if err=tx.Commit(r.Context());err!=nil {http.Error(w,"database error",500);return}
   if miniURL:=strings.TrimSpace(os.Getenv("MINI_APP_URL"));strings.HasPrefix(miniURL,"https://"){if err:=setPersonalMiniAppMenu(a.token,miniURL,in.TelegramUserID);err!=nil{log.Printf("set admin Mini App menu: %v",err)}}
   username,_:=a.botUsername(r.Context());link:=""
   if username!="" {link="https://t.me/"+username+"?start="+token}
   a.sendTelegram(in.TelegramUserID,fmt.Sprintf("Сиз WHO'S CHAT администратору болуп кошулдуңуз. Лицензияңыз 1 жылга активдүү. Сиз %d кардар чакыра аласыз; ар бир кардардын архив мөөнөтү %d ай. Жеке шилтемеңиз: %s",in.CustomerLimit,in.Months,link))
   writeJSON(w,200,map[string]any{"ok":true,"invite_link":link,"customer_limit":in.CustomerLimit,"months":in.Months,"license_expires_at":time.Now().AddDate(1,0,0)});return
  }
  if r.Method != http.MethodDelete { http.Error(w,"method not allowed",405); return }
  id,err:=strconv.ParseInt(r.URL.Query().Get("telegram_user_id"),10,64)
  if err!=nil||id<=0 {http.Error(w,"invalid telegram_user_id",400);return}
  if id==uid { http.Error(w,"cannot deactivate owner",400); return }
  _,err=a.db.Exec(r.Context(),`UPDATE service_admins SET is_active=FALSE WHERE telegram_user_id=$1`,id)
  if err!=nil {http.Error(w,"database error",500);return}
  _,_=a.db.Exec(r.Context(),`UPDATE admin_invites SET is_active=FALSE WHERE admin_user_id=$1`,id)
  writeJSON(w,200,map[string]any{"ok":true});return
 default:
  http.NotFound(w,r)
 }
}

func customerTariffAmount(plan string,count int64)(int64,error) {
 if count<1||count>9223372036854775807/2000 {return 0,fmt.Errorf("customer count is outside the supported range")}
 switch plan {
 case "private": return count*1000,nil
 case "full": return count*2000,nil
 default: return 0,fmt.Errorf("unknown customer plan")
 }
}
