const tg=window.Telegram?.WebApp;tg?.ready();tg?.expand();
const initData=tg?.initData||"";const headers={"X-Telegram-Init-Data":initData};
const $=id=>document.getElementById(id);let currentAccount=null,currentChats=[];
function show(view,title){["accountsView","chatsView","messagesView","adminView"].forEach(id=>$(id).classList.toggle("hidden",id!==view));$("back").classList.toggle("hidden",view==="accountsView");$("subtitle").textContent=title||"Личный архив"}
async function api(path){const r=await fetch(path,{headers});if(!r.ok){if(r.status===401||r.status===403)throw Error("Нет доступа. Откройте Mini App из Telegram под аккаунтом администратора.");throw Error("Ошибка сервера: "+r.status)}return r.json()}
function node(tag,cls,text){const e=document.createElement(tag);if(cls)e.className=cls;if(text!==undefined)e.textContent=text;return e}
async function loadAccounts(){try{const rows=await api("/api/accounts");$("accountList").replaceChildren();if(!rows.length){$("accountList").append(node("div","empty","Пока нет подключённых аккаунтов. Владелец должен подключить Telegram Business и отправить боту /share."));return}rows.forEach(a=>{const item=node("button","account");item.type="button";item.append(node("strong","",a.first_name||("Аккаунт "+a.id)),node("small","",a.username?"@"+a.username:"Telegram ID: "+a.owner_id),node("span",a.sharing?"status on":"status",a.sharing?"Доступ разрешён":"Ожидается согласие владельца"));item.onclick=()=>loadChats(a);$("accountList").append(item)})}catch(e){$("accountList").replaceChildren(node("div","empty",e.message))}}
async function loadChats(a){currentAccount=a;$("accountTitle").textContent=a.first_name||"Чаты";try{currentChats=await api("/api/chats?account_id="+a.id);renderChats(currentChats);show("chatsView","Аккаунт")}catch(e){$("chatList").replaceChildren(node("div","empty",e.message));show("chatsView","Аккаунт")}}
function renderChats(rows){$("chatList").replaceChildren();if(!rows.length){$("chatList").append(node("div","empty","Разрешённых чатов пока нет."));return}rows.forEach(c=>{const item=node("button","chat");item.type="button";item.append(node("span","avatar",(c.title||c.username||"?").trim().slice(0,1).toUpperCase()));const body=node("span","chatbody");body.append(node("strong","",c.title||c.username||"Чат"),node("small","",c.last_message_text||c.type||""));item.append(body,node("small","time",c.last_at?new Date(c.last_at).toLocaleTimeString([],{hour:"2-digit",minute:"2-digit"}):""));item.onclick=()=>loadMessages(c);$("chatList").append(item)})}
async function loadMedia(messageId,element,kind,revision=false){
 try{
  const response=await fetch(revision?"/api/revision-media?revision_id="+encodeURIComponent(messageId):"/api/media?message_id="+encodeURIComponent(messageId),{headers});
  if(!response.ok)throw Error("Не удалось загрузить медиа: "+response.status);
  const blob=await response.blob();
  if(kind==="sticker_animated"){
   if(!window.lottie)throw Error("Не удалось загрузить проигрыватель анимированных стикеров.");
   let bytes=await blob.arrayBuffer();
   if(typeof DecompressionStream!=="undefined"){
    try{const stream=new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"));bytes=await new Response(stream).arrayBuffer()}catch(_){}
   }
   const animationData=JSON.parse(new TextDecoder().decode(bytes));
   const player=node("div","sticker animatedSticker");
   element.replaceWith(player);
   window.lottie.loadAnimation({container:player,renderer:"svg",loop:true,autoplay:true,animationData});
   return;
  }
  element.src=URL.createObjectURL(blob);
  if(element.tagName==="A"){element.download="whos-chat-file";element.textContent="Открыть файл"}
 }catch(e){element.replaceWith(node("small","stamp",e.message))}
}
function renderMessageMedia(m,bubble){
 if(!m.media_kind)return;
 let el;
 switch(m.media_kind){
  case "photo": el=node("img","media");el.alt="Фото";break;
  case "video": case "animation": el=node("video","media");el.controls=true;el.playsInline=true;break;
  case "video_note": el=node("video","media roundVideo");el.controls=true;el.playsInline=true;break;
  case "sticker_video": el=node("video","media");el.controls=true;el.playsInline=true;break;
  case "sticker_animated": case "sticker_video": case "sticker": {
   const pack=(m.media_file_name||"").trim();
   const link=node("a","stickerTap");
   if(pack){link.href="https://t.me/addstickers/"+encodeURIComponent(pack);link.target="_blank";link.rel="noopener";link.title="Открыть набор стикеров"}
   else {link.href="#";link.title="Набор этого стикера недоступен"}
   if(m.media_kind==="sticker_animated"){el=node("div","sticker animatedSticker")}
   else if(m.media_kind==="sticker_video"){el=node("video","sticker");el.muted=true;el.loop=true;el.autoplay=true;el.playsInline=true}
   else {el=node("img","sticker");el.alt="Стикер"}
   link.append(el);bubble.append(link);loadMedia(m.id,el,m.media_kind);return;
  }
  case "voice": case "audio": el=node("audio","media");el.controls=true;break;

  case "location": case "venue": case "contact": bubble.append(node("div","mediaInfo",m.text||"Вложение"));return;
  default: el=node("a","mediaLink","Загрузка файла…");el.target="_blank";el.rel="noopener";break;
 }
 bubble.append(el);loadMedia(m.id,el,m.media_kind);
}
async function loadMessages(c){$("dialogTitle").textContent=c.title||"Диалог";$("dialogSub").textContent=c.username?"@"+c.username:"";try{const [rows,revisions]=await Promise.all([api("/api/messages?chat_id="+c.id),api("/api/revisions?chat_id="+c.id)]);const revisionMap=new Map();revisions.forEach(v=>{if(!revisionMap.has(v.telegram_message_id))revisionMap.set(v.telegram_message_id,[]);revisionMap.get(v.telegram_message_id).push(v)});$("messageList").replaceChildren();if(!rows.length)$("messageList").append(node("div","empty","Сообщений пока нет."));rows.forEach(m=>{const bubble=node("article",m.direction==="outgoing"?"bubble outgoing":"bubble");if(m.deleted)bubble.classList.add("deleted");if(m.text&&m.media_kind!=="sticker"&&m.media_kind!=="location"&&m.media_kind!=="venue"&&m.media_kind!=="contact")bubble.append(node("div","messageText",m.text));renderMessageMedia(m,bubble);bubble.append(node("small","stamp",(m.deleted?"Удалено · ":"")+(m.sender?m.sender+" · ":"")+new Date(m.sent_at).toLocaleString()));const versions=revisionMap.get(m.telegram_message_id)||[];if(versions.length){const details=node("details","revisionList");details.append(node("summary","","Предыдущие версии ("+versions.length+")"));versions.forEach(v=>{const version=node("div","revision");version.append(node("div","revisionText",v.text||("Вложение: "+(v.media_kind||"медиа"))));if(v.media_kind){let oldMedia;if(v.media_kind==="photo"||v.media_kind==="sticker") {oldMedia=node("img","media");oldMedia.alt="Предыдущая версия"} else if(["video","animation","video_note","sticker_video"].includes(v.media_kind)){oldMedia=node("video","media");oldMedia.controls=true;oldMedia.playsInline=true}else if(["voice","audio"].includes(v.media_kind)){oldMedia=node("audio","media");oldMedia.controls=true}else{oldMedia=node("a","mediaLink","Открыть вложение");oldMedia.target="_blank";oldMedia.rel="noopener"}version.append(oldMedia);loadMedia(v.id,oldMedia,v.media_kind,true)}version.append(node("small","stamp",new Date(v.captured_at).toLocaleString()));details.append(version)});bubble.append(details)}$("messageList").append(bubble)});show("messagesView","Переписка")}catch(e){$("messageList").replaceChildren(node("div","empty",e.message));show("messagesView","Переписка")}}
$("back").onclick=()=>{if(!$("messagesView").classList.contains("hidden"))show("chatsView","Аккаунт");else show("accountsView","Личный архив")};
$("search").addEventListener("input",e=>{const q=e.target.value.toLowerCase();renderChats(currentChats.filter(c=>[c.title,c.username,c.last_message_text].join(" ").toLowerCase().includes(q)))});

async function adminPost(path,body,method="POST"){
 const response=await fetch(path,{method,headers:{...headers,"Content-Type":"application/json"},body:body?JSON.stringify(body):undefined});
 if(!response.ok){const msg=await response.text();throw Error(msg||("Ошибка сервера: "+response.status))}
 return response.json();
}
function sectionTitle(title,sub){const box=node("div","admin-section");box.append(node("h2","",title));if(sub)box.append(node("p","admin-muted",sub));return box}
async function loadAdminPanel(){
 const host=$("adminContent");host.replaceChildren(node("div","loading","Загрузка управления…"));
 try{
  const data=await api("/api/admin/overview");$("adminNav").classList.remove("hidden");host.replaceChildren();
  if(data.role==="root"){
   const summary=sectionTitle("Администраторы","Всего: "+data.admin_count+" · Ожидают оплаты: "+data.pending_payments);
   const idInput=node("input","");idInput.type="number";idInput.placeholder="Telegram ID нового админа";
   const add=node("button","primary","Добавить админа");add.onclick=async()=>{try{await adminPost("/api/admin/admins",{telegram_user_id:Number(idInput.value)});await loadAdminPanel()}catch(e){alert(e.message)}};
   summary.append(idInput,add);host.append(summary);
   const list=sectionTitle("Список админов","");
   if(!data.admins.length)list.append(node("div","empty","Администраторов пока нет."));
   data.admins.forEach(a=>{const item=node("div","admin-row");const info=node("div","admin-row-info");info.append(node("strong","",a.first_name||("ID "+a.telegram_user_id)),node("small","", "ID "+a.telegram_user_id+" · клиентов: "+a.customers+" · лицензия до "+new Date(a.license_expires_at).toLocaleDateString()));const remove=node("button","danger","Отключить");remove.onclick=async()=>{if(!confirm("Отключить этого администратора?"))return;try{await adminPost("/api/admin/admins?telegram_user_id="+a.telegram_user_id,null,"DELETE");await loadAdminPanel()}catch(e){alert(e.message)}};item.append(info,remove);list.append(item)});
   host.append(list);
  }else{
   const summary=sectionTitle("Мои клиенты","Зарегистрированы по вашей персональной ссылке: "+data.customer_count);
   summary.append(node("p","admin-muted","Новая ссылка выдаётся после одобрения вашей заявки на тариф. Поделитесь ею с клиентами — бот автоматически привяжет их к вашему аккаунту."));
   host.append(summary);
   const request=sectionTitle("Заказать места для клиентов","Тариф действует 1 месяц. Оплата проверяется главным администратором.");
   const plan=node("select","admin-input");plan.append(new Option("Только личные чаты — 1 000 сом / человек","private"),new Option("Чаты + каналы + группы — 2 000 сом / человек","full"));
   const count=node("input","admin-input");count.type="number";count.min="1";count.max="100";count.value="1";
   const price=node("strong","admin-price","Итого: 1 000 сом / месяц");
   const updatePrice=()=>{const n=Math.max(1,Math.min(100,Number(count.value)||1));price.textContent="Итого: "+(n*(plan.value==="full"?2000:1000)).toLocaleString("ru-RU")+" сом / месяц"};plan.onchange=updatePrice;count.oninput=updatePrice;
   const send=node("button","primary","Отправить заявку");send.onclick=async()=>{try{const result=await adminPost("/api/admin/customer-request",{plan:plan.value,count:Number(count.value)});alert("Заявка №"+result.payment_id+" отправлена. Сумма: "+result.amount_som+" сом. После проверки главный администратор пришлёт вам персональную ссылку.");await loadAdminPanel()}catch(e){alert(e.message)}};
   request.append(plan,count,price,send);host.append(request);
   const customers=sectionTitle("Мои клиенты","");
   if(!data.customers.length)customers.append(node("div","empty","Пока нет зарегистрированных клиентов."));
   data.customers.forEach(c=>{const row=node("div","admin-row");row.append(node("div","admin-row-info", (c.first_name||"Клиент")+" · ID "+c.telegram_user_id),node("small","", (c.plan==="full"?"Чаты + каналы + группы":"Личные чаты")+" · "+(c.status||"ожидает")));customers.append(row)});
   host.append(customers);
   if(!data.license_active)host.prepend(node("div","empty","Лицензия не активна. Отправьте боту /license и оплатите 5 000 сом за год."));
  }
 }catch(e){host.replaceChildren(node("div","empty",e.message))}
}
$("adminNav").onclick=async()=>{await loadAdminPanel();show("adminView","Управление")};
if(initData){loadAccounts();loadAdminPanel()}else $("accountList").replaceChildren(node("div","empty","Откройте это приложение из Telegram, используя аккаунт администратора."));

