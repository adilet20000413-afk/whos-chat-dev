package main

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "log"
 "net/http"
 "os"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
)

func randomInviteToken() (string,error) { b:=make([]byte,18); if _,err:=rand.Read(b);err!=nil{return "",err}; return hex.EncodeToString(b),nil }

func (a *App) handleAccessCommand(ctx context.Context,m TGMessage) bool {
 if m.From==nil || m.Chat.Type!="private" { return false }
 if len(m.Photo)>0 && strings.TrimSpace(m.Text)=="" {
  var paymentID int64
  err:=a.db.QueryRow(ctx,`WITH target AS (SELECT id FROM license_payments WHERE payer_user_id=$1 AND status='pending' ORDER BY created_at DESC LIMIT 1 FOR UPDATE) UPDATE license_payments p SET receipt_file_id=$2 FROM target WHERE p.id=target.id RETURNING p.id`,m.From.ID,m.Photo[len(m.Photo)-1].FileID).Scan(&paymentID)
  if err==nil { a.sendTelegram(m.Chat.ID,fmt.Sprintf("Чек төлөм өтүнүчүнө №%d тиркелди. Ырастоону күтүңүз.",paymentID)); a.sendTelegram(mustParseID(a.adminID),fmt.Sprintf("Жаңы төлөм чеги: №%d. Текшерип, /approve %d же /reject %d колдонуңуз.",paymentID,paymentID,paymentID)); a.sendTelegramPhoto(mustParseID(a.adminID),m.Photo[len(m.Photo)-1].FileID); return true }
 }
 if strings.TrimSpace(m.Text)=="" { return false }
 fields:=strings.Fields(m.Text); if len(fields)==0{return false}
 command:=strings.ToLower(strings.Split(fields[0],"@")[0])
 isRoot:=fmt.Sprint(m.From.ID)==a.adminID
 switch command {
 case "/admin_add":
  if !isRoot { a.sendTelegram(m.Chat.ID,"Бул буйрук негизги администратор үчүн."); return true }
  if len(fields)!=2 {a.sendTelegram(m.Chat.ID,"Колдонуу: /admin_add TELEGRAM_ID");return true}
  var id int64
  if _,err:=fmt.Sscan(fields[1],&id);err!=nil||id<=0 {a.sendTelegram(m.Chat.ID,"Telegram ID туура эмес.");return true}
  _,err:=a.db.Exec(ctx,`INSERT INTO service_admins(telegram_user_id,is_active) VALUES($1,TRUE) ON CONFLICT(telegram_user_id) DO UPDATE SET is_active=TRUE`,id)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Администраторду кошууда ката кетти.");return true}
  a.sendTelegram(m.Chat.ID,fmt.Sprintf("Администратор кошулду: %d. Лицензия алуу үчүн ал /license буйругун жөнөтсүн.",id));if miniURL:=os.Getenv("MINI_APP_URL"); strings.HasPrefix(miniURL,"https://") { if err:=setPersonalMiniAppMenu(a.token,miniURL,id); err!=nil { log.Printf("set admin Mini App menu: %v",err) } }
  a.sendTelegram(id,"Сиз WHO'S CHAT администратору болуп кошулдуңуз. 5 000 сомдук бир жылдык лицензия үчүн /license жазыңыз.");return true
 case "/admin_remove":
  if !isRoot {a.sendTelegram(m.Chat.ID,"Бул буйрук негизги администратор үчүн.");return true}
  if len(fields)!=2 {a.sendTelegram(m.Chat.ID,"Колдонуу: /admin_remove TELEGRAM_ID");return true}
  var id int64;if _,err:=fmt.Sscan(fields[1],&id);err!=nil||id<=0{a.sendTelegram(m.Chat.ID,"Telegram ID туура эмес.");return true}
  _,err:=a.db.Exec(ctx,`UPDATE service_admins SET is_active=FALSE WHERE telegram_user_id=$1`,id)
  if err!=nil{a.sendTelegram(m.Chat.ID,"Өчүрүүдө ката кетти.")}else{a.sendTelegram(m.Chat.ID,fmt.Sprintf("Администратор өчүрүлдү: %d",id));a.sendTelegram(id,"Администратордук укугуңуз өчүрүлдү.")}
  return true
 case "/payments":
  if !isRoot {a.sendTelegram(m.Chat.ID,"Бул буйрук негизги администратор үчүн.");return true}
  rows,err:=a.db.Query(ctx,`SELECT id,payer_user_id,purpose,amount_som,created_at,receipt_file_id<>'',COALESCE(requested_customer_count,0),COALESCE(requested_plan,'') FROM license_payments WHERE status='pending' ORDER BY created_at ASC LIMIT 100`)
  if err!=nil{a.sendTelegram(m.Chat.ID,"Төлөмдөрдү алуу мүмкүн болгон жок.");return true}
  defer rows.Close();var lines []string
  for rows.Next(){var id,payer int64;var purpose,plan string;var amount int64;var count int64;var created time.Time;var receipt bool;if rows.Scan(&id,&payer,&purpose,&amount,&created,&receipt,&count,&plan)==nil{detail:="";if purpose=="customer_access"{detail=fmt.Sprintf(" | кардар: %d | тариф: %s",count,plan)};lines=append(lines,fmt.Sprintf("#%d | user %d | %s%s | %d сом | чек: %t",id,payer,purpose,detail,amount,receipt))}}
  if len(lines)==0{lines=append(lines,"Күтүп жаткан төлөм жок.")}
  a.sendTelegram(m.Chat.ID,strings.Join(lines,"\\n"));return true
 case "/admins":
  if !isRoot {a.sendTelegram(m.Chat.ID,"Бул буйрук негизги администратор үчүн.");return true}
  rows,err:=a.db.Query(ctx,`SELECT telegram_user_id,COALESCE(license_expires_at::text,'лицензия жок'),is_active FROM service_admins ORDER BY created_at DESC LIMIT 100`)
  if err!=nil{a.sendTelegram(m.Chat.ID,"Тизмени алуу мүмкүн болгон жок.");return true}
  defer rows.Close(); var lines []string
  for rows.Next(){var id int64;var exp string;var active bool;if rows.Scan(&id,&exp,&active)==nil{lines=append(lines,fmt.Sprintf("%d | %s | active=%t",id,exp,active))}}
  if len(lines)==0{lines=append(lines,"Администратор жок.")}
  a.sendTelegram(m.Chat.ID,strings.Join(lines,"\n"));return true
 case "/license":
  var active bool
  err:=a.db.QueryRow(ctx,`SELECT is_active FROM service_admins WHERE telegram_user_id=$1`,m.From.ID).Scan(&active)
  if err!=nil||!active{a.sendTelegram(m.Chat.ID,"Сиз администратор катары катталган жоксуз.");return true}
  var id int64
  err=a.db.QueryRow(ctx,`INSERT INTO license_payments(payer_user_id,admin_user_id,amount_som,purpose) VALUES($1,$1,5000,'admin_license') RETURNING id`,m.From.ID).Scan(&id)
  if err!=nil{a.sendTelegram(m.Chat.ID,"Ачык төлөм өтүнүчүңүз бар же базага ката кетти.");return true}
  a.sendTelegram(m.Chat.ID,fmt.Sprintf("Лицензия төлөмү №%d түзүлдү. Баасы: 5 000 сом, мөөнөтү: 1 жыл. MBANK аркылуу төлөп, чек маалыматын негизги администраторго жөнөтүңүз. Төлөм кол менен ырасталат.",id));a.sendTelegram(m.Chat.ID,"Төлөмдү текшерүү үчүн негизги администраторго чек/квитанцияны жибериңиз.");return true
 case "/customers":
  var rows pgx.Rows
  var err error
  if isRoot { rows,err=a.db.Query(ctx,`SELECT telegram_user_id,username,first_name,created_at FROM invited_customers ORDER BY created_at DESC LIMIT 100`) } else { rows,err=a.db.Query(ctx,`SELECT telegram_user_id,username,first_name,created_at FROM invited_customers WHERE admin_user_id=$1 ORDER BY created_at DESC LIMIT 100`,m.From.ID) }
  if err!=nil{a.sendTelegram(m.Chat.ID,"Кардарларды алуу мүмкүн болгон жок.");return true}
  defer rows.Close();var lines []string
  for rows.Next(){var id int64;var username,first string;var created time.Time;if rows.Scan(&id,&username,&first,&created)==nil{lines=append(lines,fmt.Sprintf("%d | %s %s | %s",id,first,username,created.Format("2006-01-02")))}}
  if len(lines)==0{lines=append(lines,"Кардар жок.")}
  a.sendTelegram(m.Chat.ID,strings.Join(lines,"\\n"));return true
 case "/invite":
  var inviteToken string
  err:=a.db.QueryRow(ctx,`SELECT token FROM admin_invites WHERE admin_user_id=$1 AND payment_id IS NOT NULL AND is_active=TRUE AND uses<max_uses AND expires_at>NOW() ORDER BY created_at DESC LIMIT 1`,m.From.ID).Scan(&inviteToken)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Азыр активдүү чакыруу шилтемеси жок. Mini App'тагы «Управление» бөлүмүнөн тарифке өтүнүч жөнөтүңүз.");return true}
  username,err:=a.botUsername(ctx);if err!=nil {a.sendTelegram(m.Chat.ID,"Шилтемени алуу убактылуу мүмкүн болгон жок.");return true}
  a.sendTelegram(m.Chat.ID,"Сиздин бекитилген тариф боюнча чакыруу шилтемеңиз:\nhttps://t.me/"+username+"?start="+inviteToken);return true
 case "/customer_enable","/customer_disable":
  if len(fields)!=2 {a.sendTelegram(m.Chat.ID,"Колдонуу: /customer_enable TELEGRAM_ID же /customer_disable TELEGRAM_ID");return true}
  var customerID int64
  if _,err:=fmt.Sscan(fields[1],&customerID);err!=nil||customerID<=0 {a.sendTelegram(m.Chat.ID,"Кардардын Telegram ID'си туура эмес.");return true}
  var adminID int64
  err:=a.db.QueryRow(ctx,`SELECT admin_user_id FROM invited_customers WHERE telegram_user_id=$1`,customerID).Scan(&adminID)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Бул кардар чакыруу аркылуу катталган эмес.");return true}
  if !isRoot && adminID!=m.From.ID {a.sendTelegram(m.Chat.ID,"Бул кардар сиздин тизмеңизде жок.");return true}
  if command=="/customer_disable" {
   _,err=a.db.Exec(ctx,`UPDATE archive_entitlements SET status='revoked' WHERE customer_user_id=$1 AND admin_user_id=$2 AND status='active'`,customerID,adminID)
   if err!=nil{a.sendTelegram(m.Chat.ID,"Уруксатты өчүрүүдө ката кетти.")}else{a.sendTelegram(m.Chat.ID,"Кардардын Mini App уруксаты өчүрүлдү.");a.sendTelegram(customerID,"WHO'S CHAT архивине кирүү уруксаты өчүрүлдү.")}
   return true
  }
  var licenseExpiry time.Time
  err=a.db.QueryRow(ctx,`SELECT license_expires_at FROM service_admins WHERE telegram_user_id=$1 AND is_active=TRUE AND license_expires_at>NOW()`,adminID).Scan(&licenseExpiry)
  if err!=nil{a.sendTelegram(m.Chat.ID,"Кардардын уруксатын берүү үчүн администратордун лицензиясы активдүү болушу керек.");return true}
  _,err=a.db.Exec(ctx,`INSERT INTO archive_entitlements(admin_user_id,customer_user_id,plan,status,amount_som,approved_at,approved_by,expires_at) VALUES($1,$2,'full','active',0,NOW(),$3,$4) ON CONFLICT(admin_user_id,customer_user_id) DO UPDATE SET status='active',expires_at=EXCLUDED.expires_at,approved_at=NOW(),approved_by=EXCLUDED.approved_by`,adminID,customerID,m.From.ID,licenseExpiry)
  if err!=nil {
   _,err=a.db.Exec(ctx,`UPDATE archive_entitlements SET status='active',expires_at=$3,approved_at=NOW(),approved_by=$4 WHERE admin_user_id=$1 AND customer_user_id=$2`,adminID,customerID,licenseExpiry,m.From.ID)
  }
  if err!=nil{a.sendTelegram(m.Chat.ID,"Кардарга уруксат берүүдө ката кетти.")}else{a.sendTelegram(m.Chat.ID,"Кардардын Mini App уруксаты активдешти.");a.sendTelegram(customerID,"WHO'S CHAT Mini App'ка кирүү уруксатыңыз активдүү болду.")}
  return true
 case "/pay":
  a.sendTelegram(m.Chat.ID,"Сиздин Mini App уруксатыңызды администратор башкарат. Администратордон кирүү уруксатын активдештирүүнү сураныңыз.");return true
 case "/approve","/reject":
  if !isRoot {a.sendTelegram(m.Chat.ID,"Төлөмдөрдү негизги администратор гана ырастайт.");return true}
  if len(fields)!=2{a.sendTelegram(m.Chat.ID,"Колдонуу: /approve ID же /reject ID");return true}
  var id int64;if _,err:=fmt.Sscan(fields[1],&id);err!=nil||id<=0{a.sendTelegram(m.Chat.ID,"Төлөм ID туура эмес.");return true}
  if command=="/reject" {
   tag,err:=a.db.Exec(ctx,`UPDATE license_payments SET status='rejected',reviewed_at=NOW(),reviewed_by=$2 WHERE id=$1 AND status='pending'`,id,m.From.ID)
   if err!=nil||tag.RowsAffected()==0{a.sendTelegram(m.Chat.ID,"Өтүнүч табылган жок же мурда каралган.")}else{a.sendTelegram(m.Chat.ID,fmt.Sprintf("Төлөм №%d четке кагылды.",id))}
   return true
  }
  tx,err:=a.db.Begin(ctx);if err!=nil{a.sendTelegram(m.Chat.ID,"Базага туташуу катасы.");return true};defer tx.Rollback(ctx)
  var payer,adminID int64;var customerID *int64;var purpose,requestedPlan string;var requestedCount int64
  err=tx.QueryRow(ctx,`SELECT payer_user_id,admin_user_id,customer_user_id,purpose,COALESCE(requested_plan,''),COALESCE(requested_customer_count,0) FROM license_payments WHERE id=$1 AND status='pending' FOR UPDATE`,id).Scan(&payer,&adminID,&customerID,&purpose,&requestedPlan,&requestedCount)
  if err!=nil{a.sendTelegram(m.Chat.ID,"Өтүнүч табылган жок же мурда каралган.");return true}
  expiry:=oneYearFrom(time.Now())
  if purpose=="admin_license" {
   _,err=tx.Exec(ctx,`UPDATE service_admins SET license_expires_at=GREATEST(COALESCE(license_expires_at,NOW()),NOW())+INTERVAL '1 year',license_paid_at=NOW(),is_active=TRUE WHERE telegram_user_id=$1`,adminID)
   if err==nil { _,err=tx.Exec(ctx,`UPDATE archive_entitlements SET expires_at=(SELECT license_expires_at FROM service_admins WHERE telegram_user_id=$1) WHERE admin_user_id=$1 AND status='active' AND expires_at>NOW()`,adminID) }
  } else if purpose=="customer_access" && requestedCount>0 && (requestedPlan=="private"||requestedPlan=="full") {
   token,tokenErr:=randomInviteToken();if tokenErr!=nil{err=tokenErr}else{
    var inviteRows int64
    inviteTag,inviteErr:=tx.Exec(ctx,`INSERT INTO admin_invites(token,admin_user_id,max_uses,expires_at,plan,entitlement_expires_at,payment_id) SELECT $1,telegram_user_id,$2,LEAST(NOW()+INTERVAL '30 days',license_expires_at),$3,LEAST(NOW()+INTERVAL '30 days',license_expires_at),$4 FROM service_admins WHERE telegram_user_id=$5 AND is_active=TRUE AND license_expires_at>NOW()`,token,requestedCount,requestedPlan,id,adminID)
    err=inviteErr
    if err==nil {inviteRows=inviteTag.RowsAffected();if inviteRows==0{err=fmt.Errorf("admin license is not active")}}
    if err==nil {_,err=tx.Exec(ctx,`UPDATE license_payments SET invite_token=$2 WHERE id=$1`,id,token)}
   }
  } else if customerID!=nil {
   _,err=tx.Exec(ctx,`INSERT INTO archive_entitlements(admin_user_id,customer_user_id,plan,status,amount_som,approved_at,approved_by,expires_at) VALUES($1,$2,'full','active',5000,NOW(),$3,$4)`,adminID,*customerID,m.From.ID,expiry)
  } else {err=fmt.Errorf("customer request details missing")}
  if err==nil {_,err=tx.Exec(ctx,`UPDATE license_payments SET status='approved',reviewed_at=NOW(),reviewed_by=$2,license_expires_at=$3 WHERE id=$1`,id,m.From.ID,expiry)}
  if err==nil {err=tx.Commit(ctx)}
  if err!=nil{a.sendTelegram(m.Chat.ID,"Төлөмдү бекитүү ишке ашкан жок.");return true}
  a.sendTelegram(m.Chat.ID,fmt.Sprintf("Төлөм №%d бекитилди.",id))
  if purpose=="customer_access" {
   username,nameErr:=a.botUsername(ctx)
   if nameErr==nil {a.sendTelegram(payer,fmt.Sprintf("Төлөм №%d бекитилди. %d кардар үчүн жеке чакыруу шилтемеңиз (30 күн): https://t.me/%s?start=%s",id,requestedCount,username,inviteTokenForPayment(ctx,a,id)))}
  } else {a.sendTelegram(payer,fmt.Sprintf("Төлөм №%d ырасталды. WHO'S CHAT лицензияңыз активдүү.",id))}
  return true
 case "/start":
  if len(fields)>1 {a.activateInvite(ctx,m,fields[1]);return true}
  return false
 }
 return false
}

func (a *App) activateInvite(ctx context.Context,m TGMessage,token string) {
 tx,err:=a.db.Begin(ctx);if err!=nil{a.sendTelegram(m.Chat.ID,"Каттоо убактылуу иштебей жатат.");return};defer tx.Rollback(ctx)
 var adminID int64;var plan string;var entitlementExpiry *time.Time
 err=tx.QueryRow(ctx,`UPDATE admin_invites SET uses=uses+1 WHERE token=$1 AND is_active=TRUE AND uses<max_uses AND (expires_at IS NULL OR expires_at>NOW()) RETURNING admin_user_id,plan,entitlement_expires_at`,token).Scan(&adminID,&plan,&entitlementExpiry)
 if err!=nil{a.sendTelegram(m.Chat.ID,"Чакыруу шилтемеси жараксыз же мөөнөтү бүткөн.");return}
 var licensed bool
 err=tx.QueryRow(ctx,`SELECT is_active AND license_expires_at>NOW() FROM service_admins WHERE telegram_user_id=$1`,adminID).Scan(&licensed)
 if err!=nil||!licensed{a.sendTelegram(m.Chat.ID,"Бул администратордун лицензиясы активдүү эмес.");return}
 var existingAdmin int64
 existingErr:=tx.QueryRow(ctx,`SELECT admin_user_id FROM invited_customers WHERE telegram_user_id=$1`,m.From.ID).Scan(&existingAdmin)
 if existingErr==nil && existingAdmin!=adminID {a.sendTelegram(m.Chat.ID,"Сиз башка администратордун шилтемеси аркылуу катталгансыз.");return}
 if existingErr!=nil && existingErr!=pgx.ErrNoRows {a.sendTelegram(m.Chat.ID,"Каттоо ишке ашкан жок.");return}
 _,err=tx.Exec(ctx,`INSERT INTO invited_customers(telegram_user_id,admin_user_id,username,first_name) VALUES($1,$2,$3,$4) ON CONFLICT(telegram_user_id) DO NOTHING`,m.From.ID,adminID,m.From.Username,m.From.FirstName)
 if err!=nil{a.sendTelegram(m.Chat.ID,"Каттоо ишке ашкан жок.");return}
 if entitlementExpiry==nil {a.sendTelegram(m.Chat.ID,"Бул чакыруу үчүн тариф мөөнөтү аныкталган жок.");return}
 _,err=tx.Exec(ctx,`INSERT INTO archive_entitlements(admin_user_id,customer_user_id,plan,status,amount_som,approved_at,expires_at) VALUES($1,$2,$3,'active',0,NOW(),$4) ON CONFLICT(admin_user_id,customer_user_id) DO UPDATE SET plan=EXCLUDED.plan,status='active',expires_at=EXCLUDED.expires_at,approved_at=NOW()`,adminID,m.From.ID,plan,*entitlementExpiry)
 if err!=nil{a.sendTelegram(m.Chat.ID,"Кардар уруксатын берүүдө ката кетти.");return}
 if err=tx.Commit(ctx);err!=nil{a.sendTelegram(m.Chat.ID,"Каттоо ишке ашкан жок.");return}
 if miniURL:=strings.TrimSpace(os.Getenv("MINI_APP_URL"));strings.HasPrefix(miniURL,"https://"){if err:=setPersonalMiniAppMenu(a.token,miniURL,m.From.ID);err!=nil{log.Printf("set customer Mini App menu: %v",err)}}
 a.sendTelegram(m.Chat.ID,"Сиз WHO'S CHAT кардары катары катталдыңыз. Тарифтик уруксатыңыз активдүү. Mini App'ты төмөнкү менюдан ачыңыз.")
 a.sendTelegram(adminID,fmt.Sprintf("Жаңы кардар чакыруу шилтемеңиз аркылуу катталды: %d. Тариф: %s.",m.From.ID,plan))
}

func (a *App) sendTelegramPhoto(chatID int64,fileID string) {
 body,err:=json.Marshal(map[string]any{"chat_id":chatID,"photo":fileID})
 if err!=nil{return}
 req,err:=http.NewRequest(http.MethodPost,"https://api.telegram.org/bot"+a.token+"/sendPhoto",strings.NewReader(string(body)));if err!=nil{return}
 req.Header.Set("Content-Type","application/json")
 resp,err:=(&http.Client{Timeout:10*time.Second}).Do(req);if err!=nil{log.Printf("forward payment receipt: %v",err);return};defer resp.Body.Close()
 var result struct{OK bool `json:"ok"`;Description string `json:"description"`}
 if json.NewDecoder(resp.Body).Decode(&result)!=nil||!result.OK{log.Printf("forward payment receipt failed: %s",result.Description)}
}

func setPersonalMiniAppMenu(token,miniURL string,userID int64) error {
 payload:=map[string]any{"chat_id":userID,"menu_button":map[string]any{"type":"web_app","text":"Архив","web_app":map[string]string{"url":miniURL}}}
 body,err:=json.Marshal(payload);if err!=nil{return err}
 req,err:=http.NewRequest(http.MethodPost,"https://api.telegram.org/bot"+token+"/setChatMenuButton",strings.NewReader(string(body)));if err!=nil{return err}
 req.Header.Set("Content-Type","application/json")
 resp,err:=(&http.Client{Timeout:8*time.Second}).Do(req);if err!=nil{return err};defer resp.Body.Close()
 var result struct{OK bool `json:"ok"`;Description string `json:"description"`}
 if err=json.NewDecoder(resp.Body).Decode(&result);err!=nil{return err};if !result.OK{return fmt.Errorf("Telegram setChatMenuButton: %s",result.Description)}
 return nil
}

func (a *App) botUsername(ctx context.Context)(string,error){
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,"https://api.telegram.org/bot"+a.token+"/getMe",nil);if err!=nil{return "",err}
 resp,err:=(&http.Client{Timeout:8*time.Second}).Do(req);if err!=nil{return "",err};defer resp.Body.Close()
 var result struct{OK bool `json:"ok"`;Result struct{Username string `json:"username"`}`json:"result"`}
 if err=json.NewDecoder(resp.Body).Decode(&result);err!=nil{return "",err};if !result.OK||result.Result.Username==""{return "",fmt.Errorf("getMe did not return bot username")}
 return result.Result.Username,nil
}

func oneYearFrom(t time.Time) time.Time { return t.AddDate(1,0,0) }

var _ = pgx.ErrNoRows
var _ = log.Printf

func inviteTokenForPayment(ctx context.Context,a *App,paymentID int64) string {
 var token string
 if err:=a.db.QueryRow(ctx,`SELECT COALESCE(invite_token,'') FROM license_payments WHERE id=$1`,paymentID).Scan(&token);err!=nil{return ""}
 return token
}
