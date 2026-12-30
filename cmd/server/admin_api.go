package main

import (
 "context"
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "net/http"
 "net/url"
 "os"
 "sort"
 "strconv"
 "strings"
 "time"
)

func (a *App) authUser(w http.ResponseWriter,r *http.Request)(int64,string,bool) {
 initData:=r.Header.Get("X-Telegram-Init-Data")
 if initData=="" { http.Error(w,"Telegram Mini App authentication required",401); return 0,"",false }
 vals,err:=url.ParseQuery(initData); if err!=nil { http.Error(w,"invalid init data",401); return 0,"",false }
 hash:=vals.Get("hash"); if hash=="" { http.Error(w,"missing hash",401); return 0,"",false }; vals.Del("hash")
 keys:=make([]string,0,len(vals)); for k:=range vals { keys=append(keys,k) }; sort.Strings(keys)
 parts:=make([]string,0,len(keys)); for _,k:=range keys { parts=append(parts,k+"="+vals.Get(k)) }
 secret:=hmac.New(sha256.New,[]byte("WebAppData")); secret.Write([]byte(a.token))
 mac:=hmac.New(sha256.New,secret.Sum(nil)); mac.Write([]byte(strings.Join(parts,"\n")))
 got,err:=hex.DecodeString(hash); if err!=nil || !hmac.Equal(got,mac.Sum(nil)) { http.Error(w,"invalid Telegram signature",401); return 0,"",false }
 authDate,_:=strconv.ParseInt(vals.Get("auth_date"),10,64)
 if authDate==0 || time.Since(time.Unix(authDate,0))>24*time.Hour || time.Unix(authDate,0).After(time.Now().Add(60*time.Second)) { http.Error(w,"expired init data",401); return 0,"",false }
 var user struct{ ID int64 }
 if json.Unmarshal([]byte(vals.Get("user")),&user)!=nil || user.ID<=0 { http.Error(w,"invalid Telegram user",401); return 0,"",false }
 if strconv.FormatInt(user.ID,10)==a.adminID { return user.ID,"owner",true }
 var valid bool
 err=a.db.QueryRow(r.Context(),"SELECT EXISTS(SELECT 1 FROM admin_licenses WHERE telegram_user_id=$1 AND status='active' AND expires_at>NOW())",user.ID).Scan(&valid)
 if err!=nil || !valid { http.Error(w,"Mini App доступен только владельцу и активным администраторам",403); return 0,"",false }
 return user.ID,"admin",true
}

func (a *App) me(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet { http.Error(w,"method not allowed",405); return }
 uid,role,ok:=a.authUser(w,r); if !ok{return}
 bot:=strings.TrimPrefix(os.Getenv("BOT_USERNAME"),"@")
 if role=="owner" { writeJSON(w,200,map[string]any{"role":"owner","bot_username":bot}); return }
 var id int64; var code string; var months,customers int; var expires time.Time; var allowPrivate,allowGroups bool
 err:=a.db.QueryRow(r.Context(),"SELECT l.id,l.invite_code,l.duration_months,l.expires_at,COUNT(c.customer_user_id),l.allow_private_chats,l.allow_groups_channels FROM admin_licenses l LEFT JOIN customer_assignments c ON c.admin_license_id=l.id WHERE l.telegram_user_id=$1 AND l.status='active' AND l.expires_at>NOW() GROUP BY l.id",uid).Scan(&id,&code,&months,&expires,&customers,&allowPrivate,&allowGroups)
 if err!=nil { http.Error(w,"admin license inactive or expired",403); return }
 writeJSON(w,200,map[string]any{"role":"admin","id":id,"invite_code":code,"months":months,"expires_at":expires,"customers":customers,"allow_private_chats":allowPrivate,"allow_groups_channels":allowGroups,"bot_username":bot})
}

func (a *App) admins(w http.ResponseWriter,r *http.Request) {
 _,role,ok:=a.authUser(w,r); if !ok{return}; if role!="owner" { http.Error(w,"owner only",403); return }
 if r.Method==http.MethodGet {
  rows,err:=a.db.Query(r.Context(),"SELECT l.id,l.invite_code,l.status,l.duration_months,l.price_som,l.expires_at,COUNT(c.customer_user_id) FROM admin_licenses l LEFT JOIN customer_assignments c ON c.admin_license_id=l.id GROUP BY l.id ORDER BY l.created_at DESC")
  if err!=nil { http.Error(w,"database error",500); return }; defer rows.Close()
  out:=[]map[string]any{}; bot:=strings.TrimPrefix(os.Getenv("BOT_USERNAME"),"@")
  for rows.Next() { var id int64; var code,status string; var months,customers int; var price float64; var expires *time.Time
   if rows.Scan(&id,&code,&status,&months,&price,&expires,&customers)==nil { link:=""; if bot!="" { link="https://t.me/"+bot+"?start=admin_"+code }; out=append(out,map[string]any{"id":id,"invite_code":code,"status":status,"months":months,"price_som":price,"expires_at":expires,"customers":customers,"link":link}) }
  }
  writeJSON(w,200,out); return
 }
 if r.Method!=http.MethodPost { http.Error(w,"method not allowed",405); return }
 var req struct { Count int `json:"count"`; Months int `json:"months"`; Price float64 `json:"price_som"`; AllowPrivate bool `json:"allow_private_chats"`; AllowGroups bool `json:"allow_groups_channels"` }
 r.Body=http.MaxBytesReader(w,r.Body,1<<20)
 if json.NewDecoder(r.Body).Decode(&req)!=nil || req.Count<1 || req.Count>10 || req.Months<1 || req.Months>3 || req.Price<0 || req.Price>10000000 { http.Error(w,"invalid license settings",400); return }
 bot:=strings.TrimPrefix(os.Getenv("BOT_USERNAME"),"@"); if bot=="" { http.Error(w,"BOT_USERNAME is not configured",503); return }
 tx,err:=a.db.Begin(r.Context()); if err!=nil { http.Error(w,"database error",500); return }; defer tx.Rollback(r.Context())
 out:=make([]map[string]any,0,req.Count)
 for i:=0;i<req.Count;i++ { b:=make([]byte,12); if _,err=rand.Read(b);err!=nil { http.Error(w,"random code generation failed",500); return }; code:=hex.EncodeToString(b); var id int64
  if err=tx.QueryRow(r.Context(),"INSERT INTO admin_licenses(invite_code,duration_months,price_som,allow_private_chats,allow_groups_channels) VALUES($1,$2,$3,$4,$5) RETURNING id",code,req.Months,req.Price,req.AllowPrivate,req.AllowGroups).Scan(&id);err!=nil { http.Error(w,"database error",500); return }
  out=append(out,map[string]any{"id":id,"invite_code":code,"status":"pending","months":req.Months,"price_som":req.Price,"customers":0,"link":"https://t.me/"+bot+"?start=admin_"+code})
 }
 if err=tx.Commit(r.Context());err!=nil { http.Error(w,"database error",500); return }; writeJSON(w,201,out)
}

func (a *App) inviteStart(ctx context.Context,chatID,userID int64,code string) {
 if code=="" { return }
 tx,err:=a.db.Begin(ctx); if err!=nil { a.sendTelegram(chatID,"Ошибка базы данных. Попробуйте позже."); return }; defer tx.Rollback(ctx)
 var licenseID int64; var adminID *int64; var status string
 err=tx.QueryRow(ctx,"SELECT id,telegram_user_id,status FROM admin_licenses WHERE invite_code=$1 FOR UPDATE",code).Scan(&licenseID,&adminID,&status)
 if err!=nil { a.sendTelegram(chatID,"Приглашение не найдено."); return }
 if status=="pending" && adminID==nil {
  _,err=tx.Exec(ctx,"UPDATE admin_licenses SET telegram_user_id=$1,status='active',activated_at=NOW(),expires_at=NOW()+duration_months*INTERVAL '1 month' WHERE id=$2",userID,licenseID)
  if err==nil { err=tx.Commit(ctx) }; if err!=nil { a.sendTelegram(chatID,"Не удалось активировать лицензию."); return }
  a.sendTelegram(chatID,"Лицензия администратора WHO'S CHAT активирована. Откройте Mini App в боте."); return
 }
 if status!="active" || adminID==nil { a.sendTelegram(chatID,"Приглашение недействительно или лицензия неактивна."); return }
 if *adminID==userID { a.sendTelegram(chatID,"Вы уже администратор WHO'S CHAT. Откройте Mini App в меню бота."); return }
 _,err=tx.Exec(ctx,"INSERT INTO customer_assignments(customer_user_id,admin_license_id) VALUES($1,$2) ON CONFLICT(customer_user_id) DO NOTHING",userID,licenseID)
 if err==nil { _,err=tx.Exec(ctx,"UPDATE business_accounts SET assigned_admin_license_id=(SELECT admin_license_id FROM customer_assignments WHERE customer_user_id=$1) WHERE owner_user_id=$1",userID) }
 if err==nil { err=tx.Commit(ctx) }; if err!=nil { a.sendTelegram(chatID,"Не удалось привязать аккаунт. Попробуйте позже."); return }
 a.sendTelegram(chatID,"Вы подключены как клиент WHO'S CHAT. Подключите Telegram Business и отправьте /share для явного разрешения на архивирование. Панель администратора вам недоступна.")
}

func (a *App) accountAllowed(ctx context.Context,uid int64,role string,accountID int64) bool {
 var allowed bool
 if role=="owner" { _=a.db.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM business_accounts WHERE id=$1)",accountID).Scan(&allowed) } else { _=a.db.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM business_accounts a JOIN admin_licenses l ON l.id=a.assigned_admin_license_id WHERE a.id=$1 AND l.telegram_user_id=$2 AND l.status='active' AND l.expires_at>NOW())",accountID,uid).Scan(&allowed) }
 return allowed
}

func (a *App) chatAllowed(ctx context.Context,uid int64,role string,chatID int64) bool {
 var allowed bool
 err:=a.db.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM chats c JOIN business_accounts b ON b.id=c.account_id LEFT JOIN admin_licenses l ON l.id=b.assigned_admin_license_id WHERE c.id=$1 AND ($2='owner' OR (l.telegram_user_id=$3 AND l.status='active' AND l.expires_at>NOW() AND ((c.chat_type='private' AND l.allow_private_chats=TRUE) OR (c.chat_type IN ('group','supergroup','channel') AND l.allow_groups_channels=TRUE))))`,chatID,role,uid).Scan(&allowed)
 return err==nil && allowed
}

func (a *App) customers(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet { http.Error(w,"method not allowed",405); return }
 uid,role,ok:=a.authUser(w,r); if !ok{return}
 rows,err:=a.db.Query(r.Context(),"SELECT ca.customer_user_id,l.id,COALESCE(MAX(ba.owner_username),''),COALESCE(MAX(ba.owner_first_name),''),COUNT(ba.id) FROM customer_assignments ca JOIN admin_licenses l ON l.id=ca.admin_license_id LEFT JOIN business_accounts ba ON ba.owner_user_id=ca.customer_user_id WHERE ($1='owner' OR l.telegram_user_id=$2) GROUP BY ca.customer_user_id,l.id ORDER BY ca.customer_user_id",role,uid)
 if err!=nil { http.Error(w,"database error",500); return }; defer rows.Close()
 out:=[]map[string]any{}
 for rows.Next(){var uid,licenseID int64;var username,first string;var accounts int
  if rows.Scan(&uid,&licenseID,&username,&first,&accounts)==nil{out=append(out,map[string]any{"telegram_id":uid,"admin_license_id":licenseID,"username":username,"first_name":first,"accounts":accounts})}
 }
 writeJSON(w,200,out)
}
