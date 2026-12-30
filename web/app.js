const tg=window.Telegram?.WebApp;tg?.ready();tg?.expand();const initData=tg?.initData||"";const headers={"X-Telegram-Init-Data":initData,"Content-Type":"application/json"};const $=id=>document.getElementById(id);let me=null,admins=[],myLink="";
async function api(path,opts={}){const r=await fetch(path,{...opts,headers:{...headers,...opts.headers}});const data=await r.json().catch(()=>({}));if(!r.ok)throw Error(data.error||data.message||"Ошибка сервера: "+r.status);return data}
function show(id){["loading","ownerView","adminView"].forEach(x=>$(x).classList.toggle("hidden",x!==id))}
function money(n){return new Intl.NumberFormat("ru-RU").format(n)+" сом"}
function updateTotal(){const n=Number($("count").value),p=Math.max(0,Number($("price").value)||0);$("countValue").textContent=n;$("totalPrice").textContent=money(n*p)}
$("count").addEventListener("input",updateTotal);$("price").addEventListener("input",updateTotal);
function safe(tag,cls,txt){const e=document.createElement(tag);if(cls)e.className=cls;if(txt!==undefined)e.textContent=txt;return e}
let mediaObjectUrls=[];
let activeMediaRows=[];
function clearMediaUrls(){mediaObjectUrls.forEach(URL.revokeObjectURL);mediaObjectUrls=[]}
function showChatSection(section){
 $("chatMessages").classList.toggle("hidden",section!=="messages");
 $("chatMedia").classList.toggle("hidden",section!=="media");
 $("showMessages").classList.toggle("active",section==="messages");
 $("showMedia").classList.toggle("active",section==="media");
 $("chatHistory").classList.toggle("hidden",section!=="history");
 $("showHistory").classList.toggle("active",section==="history");
}
$("showMessages").addEventListener("click",()=>showChatSection("messages"));
$("showMedia").addEventListener("click",()=>showChatSection("media"));
$("showHistory").addEventListener("click",()=>loadChatHistory());
let currentChatId=null;
async function loadChatHistory(){showChatSection("history");const box=$("historyItems");box.replaceChildren(safe("div","empty","Загружаем историю…"));try{const rows=await api("/api/history?chat_id="+encodeURIComponent(currentChatId));box.replaceChildren();if(!rows.length)box.append(safe("div","empty","История изменений пуста."));rows.forEach(x=>{const card=safe("article","adminCard");card.append(safe("strong","",x.type==="deleted"?"Сообщение удалено":"Сообщение изменено"),safe("small","muted",new Date(x.changed_at).toLocaleString("ru-RU")),safe("p","muted","До: "+(x.old_text||"—")),safe("p","muted","После: "+(x.new_text||"—")));box.append(card)})}catch(err){box.replaceChildren(safe("div","empty",err.message))}}
function mediaLabel(kind){return ({photo:"Фото",video:"Видео",video_note:"Видеосообщение",animation:"Анимация",document:"Документ",voice:"Голосовое сообщение",audio:"Аудио",sticker:"Стикер",sticker_video:"Видеостикер",sticker_animated:"Анимированный стикер"})[kind]||"Медиа"}
async function renderChatMedia(kind="all"){
 const target=$("chatMediaItems");target.replaceChildren();
 const rows=activeMediaRows.filter(m=>m.media_kind&&(["photo","video","document","voice","audio"].includes(m.media_kind))&&(kind==="all"||m.media_kind===kind));
 if(!rows.length){target.append(safe("div","empty","В этом разделе нет сохранённых файлов."));return}
 for(const m of rows){
  const card=safe("article","mediaCard");
  card.append(safe("strong","",mediaLabel(m.media_kind)));
  if(m.text)card.append(safe("p","muted",m.text));
  card.append(safe("small","muted",new Date(m.sent_at).toLocaleString("ru-RU")));
  const preview=safe("div","mediaPreview","Загрузка файла…");card.append(preview);target.append(card);
  try{
   const response=await fetch("/api/media?message_id="+encodeURIComponent(m.id),{headers:{"X-Telegram-Init-Data":initData}});
   if(!response.ok)throw Error("Файл недоступен");
   const blob=await response.blob(),url=URL.createObjectURL(blob);mediaObjectUrls.push(url);
   preview.replaceChildren();
   if(m.media_kind==="photo"){const img=document.createElement("img");img.src=url;img.alt="Сохранённое фото";preview.append(img)}
   else if(m.media_kind==="video"){const video=document.createElement("video");video.src=url;video.controls=true;video.preload="metadata";preview.append(video)}
   else if(m.media_kind==="voice"||m.media_kind==="audio"){const audio=document.createElement("audio");audio.src=url;audio.controls=true;preview.append(audio)}
   else{const link=safe("a","mediaDownload","Скачать файл");link.href=url;link.download="whos-chat-"+m.id;preview.append(link)}
  }catch(err){preview.textContent=err.message}
 }
}
async function openChat(chatId,title){
 clearMediaUrls();activeMediaRows=[];currentChatId=chatId;
 const modal=$("chatModal"),list=$("chatMessages");
 $("chatModalTitle").textContent=title||"Чат";$("chatModalMeta").textContent="Загрузка переписки…";
 list.replaceChildren(safe("div","empty","Загружаем сообщения…"));$("chatMediaItems").replaceChildren();
 showChatSection("messages");modal.classList.remove("hidden");
 try{
  const rows=await api("/api/messages?chat_id="+encodeURIComponent(chatId));
  activeMediaRows=rows;
  $("chatModalMeta").textContent=rows.length+" сообщений";
  list.replaceChildren();
  if(!rows.length)list.append(safe("div","empty","В этом чате пока нет сохранённых сообщений."));
  rows.forEach(m=>{
   const item=safe("article","messageBubble "+(m.direction==="outgoing"?"outgoing":"incoming"));
   if(m.sender)item.append(safe("strong","messageSender",m.sender));
   if(m.text)item.append(safe("p","messageText",m.text));
   if(m.media_kind)item.append(safe("small","muted","Медиа: "+mediaLabel(m.media_kind)));
   item.append(safe("time","messageTime",new Date(m.sent_at).toLocaleString("ru-RU")));list.append(item);
  });
  list.scrollTop=list.scrollHeight;
  $("showMedia").textContent="Медиа ("+rows.filter(m=>["photo","video","document","voice","audio"].includes(m.media_kind)).length+")";
 }catch(err){$("chatModalMeta").textContent="Не удалось загрузить переписку";list.replaceChildren(safe("div","empty",err.message))}
}
$("exportChat").addEventListener("click",async()=>{if(!currentChatId)return;try{const response=await fetch("/api/export?chat_id="+encodeURIComponent(currentChatId),{headers:{"X-Telegram-Init-Data":initData}});if(!response.ok)throw Error("Не удалось экспортировать архив");const blob=await response.blob(),url=URL.createObjectURL(blob),a=document.createElement("a");a.href=url;a.download="whos-chat-"+currentChatId+".csv";a.click();URL.revokeObjectURL(url)}catch(err){alert(err.message)}});
document.querySelectorAll(".mediaFilter").forEach(button=>button.addEventListener("click",()=>{
 document.querySelectorAll(".mediaFilter").forEach(x=>x.classList.toggle("active",x===button));
 renderChatMedia(button.dataset.kind);
}));
$("closeChat").addEventListener("click",()=>{$("chatModal").classList.add("hidden");clearMediaUrls()});
$("chatModal").addEventListener("click",e=>{if(e.target===$("chatModal")){$("chatModal").classList.add("hidden");clearMediaUrls()}});
document.addEventListener("keydown",e=>{if(e.key==="Escape"){$("chatModal").classList.add("hidden");clearMediaUrls()}});
async function loadAdmins(){const rows=await api("/api/admins");admins=rows;$("adminList").replaceChildren();$("totalAdmins").textContent=rows.length;$("activeAdmins").textContent=rows.filter(x=>x.status==="active").length;$("totalCustomers").textContent=rows.reduce((s,x)=>s+(x.customers||0),0);if(!rows.length){$("adminList").append(safe("div","empty","Администраторов пока нет."));return}rows.forEach(a=>{const card=safe("article","adminCard");const top=safe("div","adminTop");top.append(safe("strong","","Администратор #"+a.id),safe("span","status "+a.status,a.status==="active"?"Активен":a.status==="pending"?"Ожидает активации":a.status));card.append(top,safe("p","muted",a.months+" мес. · "+money(a.price_som)+" · Клиентов: "+a.customers));if(a.expires_at)card.append(safe("small","muted","До: "+new Date(a.expires_at).toLocaleDateString("ru-RU")));if(a.link){const line=safe("div","linkBox",a.link);card.append(line);const copy=safe("button","secondary","Копировать ссылку");copy.type="button";copy.onclick=()=>navigator.clipboard.writeText(a.link);card.append(copy)}else if(a.invite_code){card.append(safe("small","muted","Код приглашения: "+a.invite_code+" (ссылка появится после настройки BOT_USERNAME)"))}$("adminList").append(card)})}
$("addForm").addEventListener("submit",async e=>{e.preventDefault();const btn=e.submitter;btn.disabled=true;btn.textContent="Создаём…";try{const count=Number($("count").value),months=Number(document.querySelector('input[name="months"]:checked').value),price=Math.max(0,Number($("price").value)||0);const created=await api("/api/admins",{method:"POST",body:JSON.stringify({count,months,price_som:price,allow_private_chats:$("allowPrivateChats").checked,allow_groups_channels:$("allowGroupsChannels").checked})});await loadAdmins();alert("Создано лицензий: "+created.length)}catch(err){alert(err.message)}finally{btn.disabled=false;btn.textContent="Создать лицензии"}});
$("refreshAdmins").onclick=()=>loadAdmins().catch(e=>alert(e.message));
async function loadCustomers(){const rows=await api("/api/customers");$("customerList").replaceChildren();if(!rows.length){$("customerList").append(safe("div","empty","Клиентов пока нет."));return}rows.forEach(c=>{const card=safe("article","adminCard");card.append(safe("strong","","👤 "+(c.first_name||"Клиент")),safe("small","muted",c.username?"@"+c.username:"Telegram ID: "+c.telegram_id),safe("small","muted","Администратор #"+c.admin_license_id+" · Аккаунтов: "+c.accounts));$("customerList").append(card)})}
async function loadAdminWorkspace(){const data=await api("/api/me");$("myCustomers").textContent=data.customers||0;$("expiresAt").textContent=data.expires_at?new Date(data.expires_at).toLocaleDateString("ru-RU"):"—";const bot=data.bot_username;if(bot&&data.invite_code){myLink="https://t.me/"+bot+"?start=admin_"+data.invite_code;$("myLink").textContent=myLink}else{$("myLink").textContent="Ссылка формируется через персональное приглашение администратора"}const customers=await api("/api/customers");$("myCustomerList").replaceChildren();if(!customers.length)$("myCustomerList").append(safe("div","empty","Вы ещё не пригласили клиентов."));customers.forEach(c=>{const card=safe("article","adminCard");card.append(safe("strong","","👤 "+(c.first_name||"Клиент")),safe("small","muted",c.username?"@"+c.username:"Telegram ID: "+c.telegram_id),safe("small","muted","Подключённых аккаунтов: "+c.accounts));$("myCustomerList").append(card)});const accounts=await api("/api/accounts");$("accountList").replaceChildren();if(!accounts.length)$("accountList").append(safe("div","empty","Клиенты ещё не подключили аккаунты."));accounts.forEach(a=>{const b=safe("div","adminCard");b.append(safe("strong","","👤 "+(a.first_name||"Клиент")),safe("small","muted",a.username?"@"+a.username:"Telegram ID: "+a.owner_id),safe("span","status "+(a.sharing?"active":"pending"),a.sharing?"Архивирование разрешено":"Ожидается /share"));$("accountList").append(b)})}
$("copyLink").onclick=()=>{if(myLink)navigator.clipboard.writeText(myLink).then(()=>alert("Ссылка скопирована"))};
$("refreshCustomers").onclick=()=>loadCustomers().catch(e=>alert(e.message));
async function boot(){if(!initData){$("loading").replaceChildren(safe("div","empty","Откройте Mini App из Telegram."));return}try{me=await api("/api/me");$("roleBadge").textContent=me.role==="owner"?"OWNER":"ADMIN";if(me.role==="owner"){show("ownerView");await loadAdmins();await loadCustomers()}else{show("adminView");await loadAdminWorkspace()}}catch(e){$("loading").replaceChildren(safe("div","empty",e.message))}}
updateTotal();
async function loadPrivateChats(prefix){
 const select=$(prefix+"AccountSelect"),list=$(prefix+"PrivateChats");
 if(!select||!list)return;
 list.replaceChildren(safe("div","empty","Загрузка личных чатов…"));
 try{
  const accounts=await api("/api/accounts");
  select.replaceChildren();
  select.append(new Option("Выберите аккаунт",""));
  accounts.filter(a=>a.enabled&&a.sharing&&a.can_read_messages).forEach(a=>{
   const label=[a.first_name,a.username?"@"+a.username:""].filter(Boolean).join(" · ")||("Аккаунт "+a.id);
   select.append(new Option(label,String(a.id)));
  });
  if(!select.value){list.replaceChildren(safe("div","empty",accounts.length?"Выберите аккаунт.":"Нет доступных подключённых аккаунтов."));return}
 }catch(err){list.replaceChildren(safe("div","empty",err.message));return}
}
async function renderPrivateChats(prefix){
 const select=$(prefix+"AccountSelect"),list=$(prefix+"PrivateChats");
 if(!select||!list||!select.value){if(list)list.replaceChildren(safe("div","empty","Выберите аккаунт."));return}
 list.replaceChildren(safe("div","empty","Загружаем чаты…"));
 try{
  const rows=await api("/api/chats?account_id="+encodeURIComponent(select.value));
  const privateChats=rows.filter(c=>c.type==="private");
  list.replaceChildren();
  if(!privateChats.length){list.append(safe("div","empty","Личных чатов пока нет."));return}
  privateChats.forEach(c=>{
   const card=safe("button","adminCard chatCard",c.title||c.username||("Telegram ID: "+c.telegram_chat_id));
   card.type="button";card.addEventListener("click",()=>openChat(c.id,c.title||c.username));
   if(c.username)card.append(safe("small","muted","@"+c.username));
   if(c.last_message_text)card.append(safe("p","muted",c.last_message_text));
   if(c.last_at)card.append(safe("small","muted",new Date(c.last_at).toLocaleString("ru-RU")));
   list.append(card);
  });
 }catch(err){list.replaceChildren(safe("div","empty",err.message))}
}
function bindPrivateChatPanel(prefix,refreshId){
 const select=$(prefix+"AccountSelect"),refresh=$(refreshId);
 if(select)select.addEventListener("change",()=>renderPrivateChats(prefix));
 if(refresh)refresh.addEventListener("click",()=>renderPrivateChats(prefix));
 loadPrivateChats(prefix);
}
async function renderGroupAndChannelChats(prefix){
 const select=$(prefix+"GroupAccountSelect"),groups=$(prefix+"Groups"),channels=$(prefix+"Channels");
 if(!select||!groups||!channels)return;
 if(!select.value){groups.replaceChildren(safe("div","empty","Выберите аккаунт."));channels.replaceChildren(safe("div","empty","Выберите аккаунт."));return}
 groups.replaceChildren(safe("div","empty","Загружаем группы…"));
 channels.replaceChildren(safe("div","empty","Загружаем каналы…"));
 try{
  const rows=await api("/api/chats?account_id="+encodeURIComponent(select.value));
  const fill=(target,items,emptyText)=>{
   target.replaceChildren();
   if(!items.length){target.append(safe("div","empty",emptyText));return}
   items.forEach(c=>{
    const card=safe("button","adminCard chatCard",c.title||c.username||("Telegram ID: "+c.telegram_chat_id));
    card.type="button";card.addEventListener("click",()=>openChat(c.id,c.title||c.username));
    if(c.username)card.append(safe("small","muted","@"+c.username));
    if(c.last_message_text)card.append(safe("p","muted",c.last_message_text));
    if(c.last_at)card.append(safe("small","muted",new Date(c.last_at).toLocaleString("ru-RU")));
    target.append(card);
   });
  };
  fill(groups,rows.filter(c=>c.type==="group"||c.type==="supergroup"),"Групп пока нет.");
  fill(channels,rows.filter(c=>c.type==="channel"),"Каналов пока нет.");
 }catch(err){groups.replaceChildren(safe("div","empty",err.message));channels.replaceChildren(safe("div","empty",err.message))}
}
function bindGroupAndChannelPanel(prefix,refreshId){
 const select=$(prefix+"GroupAccountSelect"),refresh=$(refreshId);
 if(!select)return;
 select.addEventListener("change",()=>renderGroupAndChannelChats(prefix));
 if(refresh)refresh.addEventListener("click",()=>renderGroupAndChannelChats(prefix));
 (async()=>{
  try{
   const accounts=await api("/api/accounts");
   select.replaceChildren(new Option("Выберите аккаунт",""));
   accounts.filter(a=>a.enabled&&a.sharing&&a.can_read_messages).forEach(a=>{
    const label=[a.first_name,a.username?"@"+a.username:""].filter(Boolean).join(" · ")||("Аккаунт "+a.id);
    select.append(new Option(label,String(a.id)));
   });
  }catch(err){$(prefix+"Groups").replaceChildren(safe("div","empty",err.message));$(prefix+"Channels").replaceChildren(safe("div","empty",err.message))}
 })();
}
async function bindOwnerArchiveManagement(){
 const select=$("ownerArchiveSelect"),stats=$("ownerArchiveStats"),clear=$("clearOwnerArchive");if(!select)return;
 try{const accounts=await api("/api/accounts");accounts.forEach(a=>{const label=[a.first_name,a.username?"@"+a.username:""].filter(Boolean).join(" · ")||("Аккаунт "+a.id);select.append(new Option(label,String(a.id)))})}catch(err){stats.textContent=err.message}
 async function refresh(){if(!select.value){stats.textContent="Выберите аккаунт.";clear.disabled=true;return}try{const d=await api("/api/archive?account_id="+encodeURIComponent(select.value));stats.textContent="Чатов: "+d.chats+" · Сообщений: "+d.messages+" · Архивирование: "+(d.sharing?"Включено":"Остановлено");clear.disabled=d.messages===0}catch(err){stats.textContent=err.message;clear.disabled=true}}
 select.addEventListener("change",refresh);clear.addEventListener("click",async()=>{if(!select.value||!confirm("Удалить все сообщения архива этого аккаунта? Это действие нельзя отменить."))return;clear.disabled=true;try{const d=await api("/api/archive?account_id="+encodeURIComponent(select.value),{method:"DELETE"});alert("Удалено сообщений: "+d.deleted_messages);await refresh()}catch(err){alert(err.message);clear.disabled=false}});await refresh();
}
async function initializeArchivePanels(){
 if(me?.role==="owner"){
  bindPrivateChatPanel("owner","refreshOwnerPrivateChats");
  bindGroupAndChannelPanel("owner","refreshOwnerGroupChats");
  bindOwnerArchiveManagement();
 }
 if(me?.role==="admin"){
  bindPrivateChatPanel("admin","refreshAdminPrivateChats");
  bindGroupAndChannelPanel("admin","refreshAdminGroupChats");
 }
}
const baseBoot=boot;
boot=async function(){await baseBoot();await initializeArchivePanels()};
boot();
