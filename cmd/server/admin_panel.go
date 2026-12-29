package main

import (
 "encoding/json"
 "fmt"
 "net/http"
 "os"
 "log"
 "math"
 "strconv"
 "strings"
 "time"
)

type customerTariffRequest struct {
 Plan string `json:"plan"`
 Count int `json:"count"`
}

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
   rows,err:=a.db.Query(r.Context(),`SELECT s.telegram_user_id,s.username,s.first_name,s.is_active,COALESCE(s.license_expires_at,NOW()-INTERVAL '1 day'),COUNT(DISTINCT c.telegram_user_id) FROM service_admins s LEFT JOIN invited_customers c ON c.admin_user_id=s.telegram_user_id GROUP BY s.telegram_user_id ORDER BY s.created_at DESC`)
   if err!=nil {http.Error(w,"database error",500);return}; defer rows.Close()
   admins:=[]map[string]any{}
   for rows.Next(){var id int64;var username,first string;var active bool;var expiry time.Time;var customers int
    if rows.Scan(&id,&username,&first,&active,&expiry,&customers)==nil {admins=append(admins,map[string]any{"telegram_user_id":id,"username":username,"first_name":first,"active":active,"license_expires_at":expiry,"customers":customers})}
   }
   var pending int
   _=a.db.QueryRow(r.Context(),`SELECT COUNT(*) FROM license_payments WHERE status='pending'`).Scan(&pending)
   writeJSON(w,200,map[string]any{"role":"root","admin_count":len(admins),"admins":admins,"pending_payments":pending});return
  }
  var active bool
  err:=a.db.QueryRow(r.Context(),`SELECT is_active AND license_expires_at>NOW() FROM service_admins WHERE telegram_user_id=$1`,uid).Scan(&active)
  if err!=nil {http.Error(w,"admin not found",403);return}
  rows,err:=a.db.Query(r.Context(),`SELECT c.telegram_user_id,c.username,c.first_name,c.created_at,COALESCE(e.plan,''),COALESCE(e.status,'pending'),e.expires_at FROM invited_customers c LEFT JOIN LATERAL (SELECT plan,status,expires_at FROM archive_entitlements WHERE customer_user_id=c.telegram_user_id AND admin_user_id=c.admin_user_id ORDER BY created_at DESC LIMIT 1) e ON TRUE WHERE c.admin_user_id=$1 ORDER BY c.created_at DESC`,uid)
  if err!=nil {http.Error(w,"database error",500);return};defer rows.Close()
  customers:=[]map[string]any{}
  for rows.Next(){var id int64;var username,first,plan,status string;var created time.Time;var expires *time.Time
   if rows.Scan(&id,&username,&first,&created,&plan,&status,&expires)==nil {customers=append(customers,map[string]any{"telegram_user_id":id,"username":username,"first_name":first,"created_at":created,"plan":plan,"status":status,"expires_at":expires})}
  }
  var pending int
  _=a.db.QueryRow(r.Context(),`SELECT COUNT(*) FROM license_payments WHERE admin_user_id=$1 AND purpose='customer_access' AND status='pending'`,uid).Scan(&pending)
  writeJSON(w,200,map[string]any{"role":"admin","license_active":active,"customer_count":len(customers),"customers":customers,"pending_requests":pending});return

 case "/api/admin/admins":
  if !isRoot {http.Error(w,"forbidden",403);return}
  if r.Method==http.MethodPost {
   var in struct{TelegramUserID int64 `json:"telegram_user_id"`}
   if json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in)!=nil||in.TelegramUserID<=0 {http.Error(w,"invalid telegram_user_id",400);return}
   _,err:=a.db.Exec(r.Context(),`INSERT INTO service_admins(telegram_user_id,is_active) VALUES($1,TRUE) ON CONFLICT(telegram_user_id) DO UPDATE SET is_active=TRUE`,in.TelegramUserID)
   if err!=nil {http.Error(w,"database error",500);return}
   a.sendTelegram(in.TelegramUserID,"Сиз WHO'S CHAT администратору болуп кошулдуңуз. Лицензия алуу үчүн /license жазыңыз.")
   if miniURL:=strings.TrimSpace(os.Getenv("MINI_APP_URL"));strings.HasPrefix(miniURL,"https://"){if err:=setPersonalMiniAppMenu(a.token,miniURL,in.TelegramUserID);err!=nil{log.Printf("set admin Mini App menu: %v",err)}}
   writeJSON(w,200,map[string]any{"ok":true});return
  }
  id,err:=strconv.ParseInt(r.URL.Query().Get("telegram_user_id"),10,64)
  if err!=nil||id<=0 {http.Error(w,"invalid telegram_user_id",400);return}
  _,err=a.db.Exec(r.Context(),`UPDATE service_admins SET is_active=FALSE WHERE telegram_user_id=$1`,id)
  if err!=nil {http.Error(w,"database error",500);return}
  writeJSON(w,200,map[string]any{"ok":true});return

 case "/api/admin/customer-request":
  if r.Method!=http.MethodPost||isRoot {http.Error(w,"forbidden",403);return}
  var in customerTariffRequest
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in)!=nil||in.Count<1||(in.Plan!="private"&&in.Plan!="full") {http.Error(w,"invalid plan or count",400);return}
  var active bool
  if err:=a.db.QueryRow(r.Context(),`SELECT is_active AND license_expires_at>NOW() FROM service_admins WHERE telegram_user_id=$1`,uid).Scan(&active);err!=nil||!active {http.Error(w,"active admin license required",403);return}
  amount,priceErr:=customerTariffAmount(in.Plan,in.Count)
  if priceErr!=nil {http.Error(w,"invalid tariff",400);return}
  var paymentID int64
  err:=a.db.QueryRow(r.Context(),`INSERT INTO license_payments(payer_user_id,admin_user_id,amount_som,purpose,requested_customer_count,requested_plan) VALUES($1,$1,$2,'customer_access',$3,$4) RETURNING id`,uid,amount,in.Count,in.Plan).Scan(&paymentID)
  if err!=nil {http.Error(w,"an open payment request may already exist",409);return}
  a.sendTelegram(mustParseID(a.adminID),fmt.Sprintf("Жаңы кардар тарифи өтүнүчү №%d: админ %d, %d кардар, %s, %d сом. Текшерүү: /approve %d же /reject %d",paymentID,uid,in.Count,in.Plan,amount,paymentID,paymentID))
  writeJSON(w,201,map[string]any{"ok":true,"payment_id":paymentID,"amount_som":amount,"count":in.Count,"plan":in.Plan})
 default:
  http.NotFound(w,r)
 }
}

func customerTariffAmount(plan string,count int)(int,error) {
 if count<1||int64(count)>int64(math.MaxInt32)/2000 {return 0,fmt.Errorf("customer count is outside the supported payment range")}
 switch plan {
 case "private": return count*1000,nil
 case "full": return count*2000,nil
 default: return 0,fmt.Errorf("unknown customer plan")
 }
}
