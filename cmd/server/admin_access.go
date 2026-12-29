package main

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "fmt"
 "log"
 "encoding/json"
 "net/http"
 "os"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
)

func randomInviteToken() (string,error) {
 b:=make([]byte,18)
 if _,err:=rand.Read(b);err!=nil{return "",err}
 return hex.EncodeToString(b),nil
}

func (a *App) handleAccessCommand(ctx context.Context,m TGMessage) bool {
 if m.From==nil || m.Chat.Type!="private" || strings.TrimSpace(m.Text)=="" { return false }
 fields:=strings.Fields(m.Text);if len(fields)==0{return false}
 command:=strings.ToLower(strings.Split(fields[0],"@")[0])
 isRoot:=fmt.Sprint(m.From.ID)==a.adminID
 switch command {
 case "/admin_add":
  a.sendTelegram(m.Chat.ID,"Администраторларды Mini App'тагы «Управление» бөлүмүнөн гана кошууга болот.")
  return true
 case "/license","/payments","/approve","/reject","/pay":
  a.sendTelegram(m.Chat.ID,"WHO'S CHAT'та төлөм бот аркылуу жүргүзүлбөйт. Администраторлорду негизги администратор Mini App аркылуу кол менен кошот.")
  return true
 case "/admin_remove":
  if !isRoot {a.sendTelegram(m.Chat.ID,"Бул буйрук негизги администратор үчүн.");return true}
  if len(fields)!=2 {a.sendTelegram(m.Chat.ID,"Колдонуу: /admin_remove TELEGRAM_ID");return true}
  var id int64
  if _,err:=fmt.Sscan(fields[1],&id);err!=nil||id<=0 {a.sendTelegram(m.Chat.ID,"Telegram ID туура эмес.");return true}
  if id==mustParseID(a.adminID) { a.sendTelegram(m.Chat.ID,"Владелец аккаунтын өчүрүүгө болбойт."); return true }
  _,err:=a.db.Exec(ctx,`UPDATE service_admins SET is_active=FALSE WHERE telegram_user_id=$1`,id)
  if err==nil {_,_=a.db.Exec(ctx,`UPDATE admin_invites SET is_active=FALSE WHERE admin_user_id=$1`,id)}
  if err!=nil {a.sendTelegram(m.Chat.ID,"Өчүрүүдө ката кетти.")} else {a.sendTelegram(m.Chat.ID,fmt.Sprintf("Администратор өчүрүлдү: %d",id));a.sendTelegram(id,"Администратордук укугуңуз өчүрүлдү.")}
  return true
 case "/admins":
  if !isRoot {a.sendTelegram(m.Chat.ID,"Бул буйрук негизги администратор үчүн.");return true}
  rows,err:=a.db.Query(ctx,`SELECT telegram_user_id,COALESCE(license_expires_at::text,'лицензия жок'),is_active FROM service_admins WHERE telegram_user_id<>$1 ORDER BY created_at DESC LIMIT 100`,m.From.ID)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Тизмени алуу мүмкүн болгон жок.");return true}
  defer rows.Close();var lines []string
  for rows.Next(){var id int64;var exp string;var active bool;if rows.Scan(&id,&exp,&active)==nil{lines=append(lines,fmt.Sprintf("%d | %s | active=%t",id,exp,active))}}
  if len(lines)==0 {lines=append(lines,"Администратор жок.")}
  a.sendTelegram(m.Chat.ID,strings.Join(lines,"\n"));return true
 case "/customers":
  var rows pgx.Rows;var err error
  if isRoot {rows,err=a.db.Query(ctx,`SELECT telegram_user_id,username,first_name,created_at FROM invited_customers ORDER BY created_at DESC LIMIT 100`)} else {rows,err=a.db.Query(ctx,`SELECT telegram_user_id,username,first_name,created_at FROM invited_customers WHERE admin_user_id=$1 ORDER BY created_at DESC LIMIT 100`,m.From.ID)}
  if err!=nil {a.sendTelegram(m.Chat.ID,"Кардарларды алуу мүмкүн болгон жок.");return true}
  defer rows.Close();var lines []string
  for rows.Next(){var id int64;var username,first string;var created time.Time;if rows.Scan(&id,&username,&first,&created)==nil{lines=append(lines,fmt.Sprintf("%d | %s %s | %s",id,first,username,created.Format("2006-01-02")))}}
  if len(lines)==0 {lines=append(lines,"Кардар жок.")}
  a.sendTelegram(m.Chat.ID,strings.Join(lines,"\n"));return true
 case "/invite":
  var token string
  err:=a.db.QueryRow(ctx,`SELECT token FROM admin_invites WHERE admin_user_id=$1 AND is_active=TRUE AND uses<max_uses AND (expires_at IS NULL OR expires_at>NOW()) ORDER BY created_at DESC LIMIT 1`,m.From.ID).Scan(&token)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Азыр активдүү чакыруу шилтемеси жок. Негизги администратордон Mini App аркылуу жаңы шилтеме алууну сураныңыз.");return true}
  username,err:=a.botUsername(ctx);if err!=nil {a.sendTelegram(m.Chat.ID,"Шилтемени алуу убактылуу мүмкүн болгон жок.");return true}
  a.sendTelegram(m.Chat.ID,"Жеке чакыруу шилтемеңиз:\nhttps://t.me/"+username+"?start="+token+"\n\nБул шилтемени жеке чатынын архивин көрүүгө уруксат бере турган адамга жөнөтүңүз. Ал @WhosChatBot ботун өзүнүн Telegram Business аккаунтуна кошуп, керектүү уруксаттарды бериши керек.")
  return true
 case "/customer_enable","/customer_disable":
  if len(fields)!=2 {a.sendTelegram(m.Chat.ID,"Колдонуу: /customer_enable TELEGRAM_ID же /customer_disable TELEGRAM_ID");return true}
  var customerID int64
  if _,err:=fmt.Sscan(fields[1],&customerID);err!=nil||customerID<=0 {a.sendTelegram(m.Chat.ID,"Кардардын Telegram ID'си туура эмес.");return true}
  var adminID int64
  err:=a.db.QueryRow(ctx,`SELECT admin_user_id FROM invited_customers WHERE telegram_user_id=$1`,customerID).Scan(&adminID)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Бул кардар чакыруу аркылуу катталган эмес.");return true}
  if !isRoot&&adminID!=m.From.ID {a.sendTelegram(m.Chat.ID,"Бул кардар сиздин тизмеңизде жок.");return true}
  if command=="/customer_disable" {
   _,err=a.db.Exec(ctx,`UPDATE archive_entitlements SET status='revoked' WHERE customer_user_id=$1 AND admin_user_id=$2 AND status='active'`,customerID,adminID)
   if err!=nil {a.sendTelegram(m.Chat.ID,"Уруксатты өчүрүүдө ката кетти.")} else {a.sendTelegram(m.Chat.ID,"Кардардын архивге кирүү уруксаты өчүрүлдү.");a.sendTelegram(customerID,"WHO'S CHAT архивине кирүү уруксаты өчүрүлдү.")}
   return true
  }
  var expiry time.Time
  err=a.db.QueryRow(ctx,`SELECT license_expires_at FROM service_admins WHERE telegram_user_id=$1 AND is_active=TRUE AND license_expires_at>NOW()`,adminID).Scan(&expiry)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Администратордун лицензиясы активдүү болушу керек.");return true}
  _,err=a.db.Exec(ctx,`INSERT INTO archive_entitlements(admin_user_id,customer_user_id,plan,status,amount_som,approved_at,approved_by,expires_at) VALUES($1,$2,'full','active',0,NOW(),$3,$4) ON CONFLICT(admin_user_id,customer_user_id) DO UPDATE SET status='active',expires_at=EXCLUDED.expires_at,approved_at=NOW(),approved_by=EXCLUDED.approved_by`,adminID,customerID,m.From.ID,expiry)
  if err!=nil {a.sendTelegram(m.Chat.ID,"Кардарга уруксат берүүдө ката кетти.")} else {a.sendTelegram(m.Chat.ID,"Кардардын архивге кирүү уруксаты активдешти.");a.sendTelegram(customerID,"WHO'S CHAT кызматына кирүү уруксатыңыз активдүү болду.")}
  return true
 case "/start":
  if len(fields)>1 && isAdminInviteToken(fields[1]) {a.activateInvite(ctx,m,fields[1]);return true}
  return false
 }
 return false
}

func isAdminInviteToken(token string) bool {
	if len(token) != 36 { return false }
	for _, r := range token {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) { return false }
	}
	return true
}

func (a *App) activateInvite(ctx context.Context,m TGMessage,token string) {
 tx,err:=a.db.Begin(ctx);if err!=nil {a.sendTelegram(m.Chat.ID,"Каттоо убактылуу иштебей жатат.");return};defer tx.Rollback(ctx)
 var adminID int64
 existingErr:=tx.QueryRow(ctx,`SELECT admin_user_id FROM invited_customers WHERE telegram_user_id=$1`,m.From.ID).Scan(&adminID)
 if existingErr==nil {a.sendTelegram(m.Chat.ID,"Сиз буга чейин администраторго катталгансыз.");return}
 if existingErr!=nil&&existingErr!=pgx.ErrNoRows {a.sendTelegram(m.Chat.ID,"Каттоо ишке ашкан жок.");return}
 var plan string;var months int
 err=tx.QueryRow(ctx,`UPDATE admin_invites SET uses=uses+1 WHERE token=$1 AND is_active=TRUE AND uses<max_uses AND (expires_at IS NULL OR expires_at>NOW()) RETURNING admin_user_id,plan,duration_months`,token).Scan(&adminID,&plan,&months)
 if err!=nil {a.sendTelegram(m.Chat.ID,"Чакыруу шилтемеси жараксыз же мөөнөтү бүткөн.");return}
 var licensed bool
 if adminID==mustParseID(a.adminID) { licensed=true } else { err=tx.QueryRow(ctx,`SELECT is_active AND license_expires_at>NOW() FROM service_admins WHERE telegram_user_id=$1`,adminID).Scan(&licensed) }
 if err!=nil||!licensed {a.sendTelegram(m.Chat.ID,"Бул администратордун лицензиясы активдүү эмес.");return}
 _,err=tx.Exec(ctx,`INSERT INTO invited_customers(telegram_user_id,admin_user_id,username,first_name) VALUES($1,$2,$3,$4)`,m.From.ID,adminID,m.From.Username,m.From.FirstName)
 if err!=nil {a.sendTelegram(m.Chat.ID,"Каттоо ишке ашкан жок.");return}
 _,err=tx.Exec(ctx,`INSERT INTO archive_entitlements(admin_user_id,customer_user_id,plan,status,amount_som,approved_at,expires_at) VALUES($1,$2,$3,'active',0,NOW(),NOW()+make_interval(months => $4)) ON CONFLICT(admin_user_id,customer_user_id) DO UPDATE SET plan=EXCLUDED.plan,status='active',expires_at=EXCLUDED.expires_at,approved_at=NOW()`,adminID,m.From.ID,plan,months)
 if err!=nil {a.sendTelegram(m.Chat.ID,"Кардар уруксатын берүүдө ката кетти.");return}
 if err=tx.Commit(ctx);err!=nil {a.sendTelegram(m.Chat.ID,"Каттоо ишке ашкан жок.");return}
 if miniURL:=strings.TrimSpace(os.Getenv("MINI_APP_URL")); strings.HasPrefix(miniURL,"https://") {
   if err:=setPersonalMiniAppMenu(a.token,miniURL,m.From.ID); err!=nil { log.Printf("set customer Mini App menu: %v",err) }
  }
  a.sendTelegram(m.Chat.ID,"Сиз WHO'S CHAT кардары катары катталдыңыз. Эми @WhosChatBot ботун Telegram Business аккаунтуңузга кошуп, билдирүүлөрдү окууга керектүү уруксаттарды бериңиз.")
 a.sendTelegram(adminID,fmt.Sprintf("Жаңы кардар катталды: %d. Архив мөөнөтү: %d ай.",m.From.ID,months))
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
 var result struct{OK bool `json:"ok"`;Result struct{Username string `json:"username"`} `json:"result"`}
 if err=json.NewDecoder(resp.Body).Decode(&result);err!=nil{return "",err};if !result.OK||result.Result.Username==""{return "",fmt.Errorf("getMe did not return bot username")}
 return result.Result.Username,nil
}

func oneYearFrom(t time.Time) time.Time { return t.AddDate(1,0,0) }
