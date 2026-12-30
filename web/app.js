const tg=window.Telegram?.WebApp;tg?.ready();tg?.expand();
const initData=tg?.initData||"";const headers={"X-Telegram-Init-Data":initData};
const $=id=>document.getElementById(id);let currentAccount=null,currentChats=[];
function show(view,title){["accountsView","chatsView","messagesView","adminView"].forEach(id=>$(id).classList.toggle("hidden",id!==view));$("back").classList.toggle("hidden",view==="accountsView");$("subtitle").textContent=title||"Личный архив"}
async function api(path){const r=await fetch(path,{headers});if(!r.ok){if(r.status===401||r.status===403)throw Error("Нет доступа. Откройте Mini App из Telegram под аккаунтом администратора.");throw Error("Ошибка сервера: "+r.status)}return r.json()}
function node(tag,cls,text){const e=document.createElement(tag);if(cls)e.className=cls;if(text!==undefined)e.textContent=text;return e}
async function loadAccounts(){try{const rows=await api("/api/accounts");$("accountList").replaceChildren();if(!rows.length){$("accountList").append(node("div","empty","Пока нет подключённых аккаунтов. Владелец должен подключить Telegram Business и отправить боту /share."));return}rows.forEach(a=>{const item=node("button","account");item.type="button";item.append(node("strong","",a.first_name||("Аккаунт "+a.id)),node("small","",a.username?"@"+a.username:"Telegram ID: "+a.owner_id),node("span",a.sharing?"status on":"status",a.sharing?"Доступ разрешён":"Ожидается согласие владельца"));item.onclick=()=>loadChats(a);$("accountList").append(item)})}catch(e){$("accountList").replaceChildren(node("div","empty",e.message))}}
async function loadChats(a){currentAccount=a;$("accountTitle").textContent=a.first_name||"Чаты";try{currentChats=await api("/api/chats?account_id="+a.id);renderChats(currentChats);show("chatsView","Аккаунт")}catch(e){$("chatList").replaceChildren(node("div","empty",e.message));show("chatsView","Аккаунт")}}
let chatFilter="all";
function renderChats(rows){
 const host=$("chatList");host.replaceChildren();
 if(!rows.length){host.append(node("div","empty","Чатов пока нет. Telegram Business API показывает только те диалоги, из которых боту поступили доступные обновления."));return}
 const filters=node("div","chatFilters");
 [["all","Все"],["private","Личные"],["group","Группы"],["channel","Каналы"]].forEach(([value,label])=>{const b=node("button",chatFilter===value?"chatFilter active":"chatFilter",label+" · "+rows.filter(x=>value==="all"||x.kind===value).length);b.type="button";b.onclick=()=>{chatFilter=value;renderChats(rows)};filters.append(b)});
 host.append(filters);
 const shown=rows.filter(x=>chatFilter==="all"||x.kind===chatFilter);
 if(!shown.length){host.append(node("div","empty","Бул бөлүмдө азырынча катталган чат жок."));return}
 const sections=[["private","Жеке чаттар","message-circle"],["group","Группалар","users"],["channel","Каналдар","radio-tower"]];
 sections.forEach(([kind,label])=>{
  const list=shown.filter(x=>x.kind===kind);if(!list.length)return;
  const heading=node("div","chatSectionTitle",label+" · "+list.length);host.append(heading);
  list.forEach(c=>{
   const item=node("div","chatItem");
   const open=node("button","chat chatOpen");open.type="button";
   open.append(node("span","avatar",(c.title||c.username||"?").trim().slice(0,1).toUpperCase()));
   const body=node("span","chatbody");body.append(node("strong","",c.title||c.username||"Чат"),node("small","",c.last_message_text||label));
   open.append(body,node("small","time",c.last_at?new Date(c.last_at).toLocaleTimeString([],{hour:"2-digit",minute:"2-digit"}):""));
   open.onclick=()=>loadMessages(c);item.append(open);
   const link=node("a","chatLink",c.link?"↗ Telegram'да ачуу":"Шилтеме жок");
   if(c.link){link.href=c.link;link.target="_blank";link.rel="noopener noreferrer"}else{link.classList.add("disabled");link.title="Жабык чат же username жок"}
   item.append(link);host.append(item);
  });
 });
}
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
  case "sticker_animated": case "sticker_video": case "sticker": {
   const pack=(m.media_file_name||"").trim();
   const link=node("a","stickerTap");
   if(pack){link.href="https://t.me/addstickers/"+encodeURIComponent(pack);link.target="_blank";link.rel="noopener";link.title="Открыть набор стикеров"}
   else {link.href="#";link.title="Набор этого стикера недоступен";link.addEventListener("click",e=>e.preventDefault())}
   if(m.media_kind==="sticker_animated"){el=node("div","sticker animatedSticker")}
   else if(m.media_kind==="sticker_video"){el=node("video","sticker");el.muted=true;el.loop=true;el.autoplay=true;el.playsInline=true}
   else {el=node("img","sticker");el.alt="Стикер"}
   link.append(el);bubble.append(link);loadMedia(m.id,el,m.media_kind);return;
  }
  case "voice": el=node("audio","media voiceMessage");el.controls=true;el.preload="metadata";break;
  case "audio": el=node("audio","media");el.controls=true;el.preload="metadata";break;

  case "location": case "venue": case "contact": bubble.append(node("div","mediaInfo",m.text||"Вложение"));return;
  default: el=node("a","mediaLink","Загрузка файла…");el.target="_blank";el.rel="noopener";break;
 }
 bubble.append(el);loadMedia(m.id,el,m.media_kind);
}
async function loadMessages(c){$("exportChat").onclick=()=>exportChatCSV(c);$("dialogTitle").textContent=c.title||"Диалог";$("dialogSub").textContent=c.username?"@"+c.username:"";try{const [rows,revisions]=await Promise.all([api("/api/messages?chat_id="+c.id),api("/api/revisions?chat_id="+c.id)]);const revisionMap=new Map();revisions.forEach(v=>{if(!revisionMap.has(v.telegram_message_id))revisionMap.set(v.telegram_message_id,[]);revisionMap.get(v.telegram_message_id).push(v)});$("messageList").replaceChildren();if(!rows.length)$("messageList").append(node("div","empty","Сообщений пока нет."));rows.forEach(m=>{const bubble=node("article",m.direction==="outgoing"?"bubble outgoing":"bubble");if(m.deleted)bubble.classList.add("deleted");if(m.text&&m.media_kind!=="sticker"&&m.media_kind!=="location"&&m.media_kind!=="venue"&&m.media_kind!=="contact")bubble.append(node("div","messageText",m.text));renderMessageMedia(m,bubble);bubble.append(node("small","stamp",(m.deleted?"Удалено · ":"")+(m.sender?m.sender+" · ":"")+new Date(m.sent_at).toLocaleString()));const versions=revisionMap.get(m.telegram_message_id)||[];if(versions.length){const details=node("details","revisionList");details.append(node("summary","","Предыдущие версии ("+versions.length+")"));versions.forEach(v=>{const version=node("div","revision");version.append(node("div","revisionText",(v.event_type==="deleted"?"🗑 Удалено · ":"")+ (v.text||("Вложение: "+(v.media_kind||"медиа")))));if(v.media_kind){let oldMedia;if(v.media_kind==="photo"||v.media_kind==="sticker") {oldMedia=node("img","media");oldMedia.alt="Предыдущая версия"} else if(["video","animation","video_note","sticker_video"].includes(v.media_kind)){oldMedia=node("video","media");oldMedia.controls=true;oldMedia.playsInline=true}else if(["voice","audio"].includes(v.media_kind)){oldMedia=node("audio","media");oldMedia.controls=true}else{oldMedia=node("a","mediaLink","Открыть вложение");oldMedia.target="_blank";oldMedia.rel="noopener"}version.append(oldMedia);loadMedia(v.id,oldMedia,v.media_kind,true)}version.append(node("small","stamp",new Date(v.captured_at).toLocaleString()));details.append(version)});bubble.append(details)}$("messageList").append(bubble)});show("messagesView","Переписка")}catch(e){$("messageList").replaceChildren(node("div","empty",e.message));show("messagesView","Переписка")}}
$("back").onclick=()=>{if(!$("messagesView").classList.contains("hidden"))show("chatsView","Аккаунт");else show("accountsView","Личный архив")};
$("search").addEventListener("input",e=>{const q=e.target.value.toLowerCase();renderChats(currentChats.filter(c=>[c.title,c.username,c.last_message_text].join(" ").toLowerCase().includes(q)))});

async function adminPost(path,body,method="POST"){
 const response=await fetch(path,{method,headers:{...headers,"Content-Type":"application/json"},body:body?JSON.stringify(body):undefined});
 if(!response.ok){const msg=await response.text();throw Error(msg||("Ошибка сервера: "+response.status))}
 return response.json();
}
function sectionTitle(title,sub){const box=node("div","admin-section");box.append(node("h2","",title));if(sub)box.append(node("p","admin-muted",sub));return box}
function manualCustomerBox(){
 const box=sectionTitle("Добавить клиента вручную","Введите Telegram ID человека, которому вы лично подтверждаете доступ к архиву.");
 const id=node("input","admin-input");id.type="number";id.min="1";id.placeholder="Telegram ID клиента";
 const months=node("select","admin-input");months.append(new Option("1 месяц","1"),new Option("2 месяца","2"),new Option("3 месяца","3"));months.value="1";
 const add=node("button","primary","➕ Добавить клиента и активировать архив");
 const status=node("small","admin-muted","");
 add.onclick=async()=>{const value=Number(id.value);if(!Number.isSafeInteger(value)||value<=0){alert("Введите корректный Telegram ID.");return}add.disabled=true;try{const result=await adminPost("/api/admin/customers",{telegram_user_id:value,months:Number(months.value)});status.textContent="Клиент добавлен. Архив активен до "+new Date(result.expires_at).toLocaleDateString();id.value="";}catch(e){alert(e.message)}finally{add.disabled=false}};
 box.append(id,months,add,status);return box;
}

async function loadAdminPanel(){
 const host=$("adminContent");host.replaceChildren(node("div","loading","Загрузка управления…"));
 try{
  const data=await api("/api/admin/overview");$("adminNav").classList.remove("hidden");host.replaceChildren();
  if(data.role==="root"){
   const ownerBox=sectionTitle("👑 Мои клиенты","Приглашайте клиентов напрямую. Лимита по количеству нет. Клиент должен сам согласиться на архив и подключить @WhosChatBot к Telegram Business.");
   ownerBox.id="ownerInviteSection";
   const ownerMonths=node("select","admin-input");ownerMonths.append(new Option("1 месяц","1"),new Option("2 месяца","2"),new Option("3 месяца","3"));ownerMonths.value="3";
   const ownerLink=node("div","admin-row-info",data.owner_invite_link?"Ваша ссылка: "+data.owner_invite_link:"Личная ссылка ещё не создана.");
   const ownerCopy=node("button","secondary","Копировать ссылку");ownerCopy.disabled=!data.owner_invite_link;
   if(data.owner_invite_link)ownerCopy.onclick=()=>navigator.clipboard?.writeText(data.owner_invite_link);
   const ownerInvite=node("button","primary",data.owner_invite_link?"🔄 Обновить мою ссылку":"➕ Создать мою ссылку");
   ownerInvite.onclick=async()=>{try{const result=await adminPost("/api/admin/owner-invite",{months:Number(ownerMonths.value)});ownerLink.textContent="Ваша ссылка: "+result.invite_link;ownerCopy.disabled=false;ownerCopy.onclick=()=>navigator.clipboard?.writeText(result.invite_link);alert("Личная ссылка владельца создана.")}catch(e){alert(e.message)}};
   ownerBox.append(ownerMonths,ownerInvite,ownerLink,ownerCopy);
   const ownerList=sectionTitle("Мои клиенты · "+(data.owner_customer_count||0),"");
   if(!(data.owner_customers||[]).length)ownerList.append(node("div","empty","Пока нет клиентов, приглашённых владельцем."));
   (data.owner_customers||[]).forEach(c=>{const row=node("div","admin-row");row.append(node("div","admin-row-info",(c.first_name||"Клиент")+" · ID "+c.telegram_user_id),node("small","",(c.status||"ожидает")+" · "+(c.expires_at?new Date(c.expires_at).toLocaleDateString():"")));ownerList.append(row)});
   const summary=sectionTitle("Администраторы","Всего: "+data.admin_count);
   summary.append(node("p","admin-muted","Добавляйте администраторов вручную. Лицензия каждого админа — 5 000 сом за год (оплата вне бота)."));
   const form=sectionTitle("Добавить администратора","Укажите Telegram ID, лимит приглашений и срок архива для каждого приглашённого клиента.");
   const id=node("input","admin-input");id.type="number";id.placeholder="Telegram ID";id.min="1";
   const limit=node("select","admin-input");for(let n=1;n<=10;n++)limit.append(new Option(n+" кардар",String(n)));
   const months=node("select","admin-input");months.append(new Option("1 ай","1"),new Option("2 ай","2"),new Option("3 ай","3"));
   const add=node("button","primary","➕ Админди кошуу");
   add.onclick=async()=>{try{const result=await adminPost("/api/admin/admins",{telegram_user_id:Number(id.value),customer_limit:Number(limit.value),months:Number(months.value)});if(result.invite_link)alert("Админ кошулду. Жеке шилтеме:\\n"+result.invite_link);else alert("Админ кошулду.");await loadAdminPanel()}catch(e){alert(e.message)}};
   form.append(id,limit,months,add);host.append(ownerBox,ownerList,manualCustomerBox(),summary,form);
   const list=sectionTitle("Админдердин тизмеси","");
   if(!data.admins.length)list.append(node("div","empty","Администраторлор азырынча жок."));
   data.admins.forEach(a=>{const item=node("div","admin-row");const info=node("div","admin-row-info");info.append(node("strong","",a.first_name||("ID "+a.telegram_user_id)),node("small","", "ID "+a.telegram_user_id+" · кардарлар: "+a.customers+"/"+a.customer_limit+" · лицензия: "+(a.license_expires_at?new Date(a.license_expires_at).toLocaleDateString():"жок")));if(a.invite_link){const link=node("small","admin-muted","Жеке шилтеме: "+a.invite_link+"\\nКардарга жөнөтөрдөн мурун төмөнкү нускаманы бериңиз: @WhosChatBot ботун Telegram Business аккаунтуна кошуп, билдирүүлөрдү окууга уруксат берсин.");const copy=node("button","secondary","Шилтемени көчүрүү");copy.onclick=()=>navigator.clipboard?.writeText(a.invite_link);info.append(link,copy)}const remove=node("button","danger","Өчүрүү");remove.onclick=async()=>{if(!confirm("Бул администраторду өчүрөсүзбү?"))return;try{await adminPost("/api/admin/admins?telegram_user_id="+a.telegram_user_id,null,"DELETE");await loadAdminPanel()}catch(e){alert(e.message)}};item.append(info,remove);list.append(item)});
   host.append(list);
   const noalibiBox=sectionTitle("NO ALIBI — пользователи","Пользователи, которые уже открыли общий Telegram-бот и зарегистрировались в NO ALIBI. Здесь можно активировать подписку на 1, 2 или 3 месяца.");
   const noalibiID=node("input","admin-input");noalibiID.type="number";noalibiID.min="1";noalibiID.placeholder="Telegram ID пользователя NO ALIBI";
   const noalibiMonths=node("select","admin-input");noalibiMonths.append(new Option("1 месяц","1"),new Option("2 месяца","2"),new Option("3 месяца","3"));noalibiMonths.value="1";
   const noalibiGrant=node("button","primary","Активировать NO ALIBI");
   const noalibiStatus=node("small","admin-muted","");
   noalibiGrant.onclick=async()=>{const id=Number(noalibiID.value);if(!Number.isSafeInteger(id)||id<=0){alert("Введите корректный Telegram ID.");return}noalibiGrant.disabled=true;try{const result=await adminPost("/api/admin/noalibi-users",{telegram_user_id:id,months:Number(noalibiMonths.value)});noalibiStatus.textContent="Доступ активирован до "+new Date(result.subscription_until).toLocaleDateString();await refreshNoAlibiUsers()}catch(e){alert(e.message)}finally{noalibiGrant.disabled=false}};
   const noalibiSearch=node("input","admin-input");noalibiSearch.type="search";noalibiSearch.placeholder="Поиск по ID, имени или username";
   const noalibiList=node("div","admin-list");
   async function refreshNoAlibiUsers(){try{const q=encodeURIComponent(noalibiSearch.value.trim());const result=await api("/api/admin/noalibi-users?q="+q);noalibiList.replaceChildren();if(!result.users.length){noalibiList.append(node("div","empty","Пользователей NO ALIBI пока нет. Они появятся после /start в боте."));return}result.users.forEach(u=>{const row=node("div","admin-row");const details=node("div","admin-row-info");details.append(node("strong","",(u.full_name||u.username||"Пользователь")+" · ID "+u.user_id),node("small","",((u.username?"@"+u.username+" · ":"")+(u.subscription_until?"Подписка до "+new Date(u.subscription_until).toLocaleDateString():"Без активной подписки")+" · "+(u.business_connected?"Business подключён":"Business не подключён"))));const choose=node("button","secondary","Выбрать ID");choose.onclick=()=>{noalibiID.value=u.user_id;noalibiID.focus()};row.append(details,choose);noalibiList.append(row)})}catch(e){noalibiList.replaceChildren(node("div","empty",e.message))}}
   noalibiSearch.addEventListener("input",()=>refreshNoAlibiUsers());
   noalibiBox.append(noalibiID,noalibiMonths,noalibiGrant,noalibiStatus,noalibiSearch,noalibiList);host.append(noalibiBox);refreshNoAlibiUsers();
   const ownerDock=node("button","owner-client-add","👥 Клиент кошуу");
   ownerDock.type="button";
   ownerDock.onclick=()=>ownerBox.scrollIntoView({behavior:"smooth",block:"start"});
   host.append(ownerDock);
  }else{
   const summary=sectionTitle("Менин кардарларым","Жеке чакыруу шилтемеңиз аркылуу катталгандар: "+data.customer_count);
   summary.append(node("p","admin-muted","Бул шилтемени жеке чатынын архивин көрүүгө уруксат берген адамга жөнөтүңүз. Ал @WhosChatBot ботун өзүнүн Telegram Business аккаунтуна кошуп, керектүү уруксаттарды бериши керек."));
   if(data.invite_link){const link=node("div","admin-row-info","Жеке чакыруу шилтемеси: "+data.invite_link);const copy=node("button","primary","Шилтемени көчүрүү");copy.onclick=()=>navigator.clipboard?.writeText(data.invite_link);summary.append(link,copy)}
   host.append(summary,manualCustomerBox());
   const customers=sectionTitle("Менин кардарларым","");
   if(!data.customers.length)customers.append(node("div","empty","Катталган кардар азырынча жок."));
   data.customers.forEach(c=>{const row=node("div","admin-row");row.append(node("div","admin-row-info",(c.first_name||"Кардар")+" · ID "+c.telegram_user_id),node("small","", (c.plan==="full"?"Толук архив":"Жеке чаттар")+" · "+(c.status||"күтүүдө")+" · "+(c.expires_at?new Date(c.expires_at).toLocaleDateString():"")));customers.append(row)});
   host.append(customers);
   if(!data.license_active)host.prepend(node("div","empty","Администратордук лицензиянын мөөнөтү бүткөн. Негизги администраторго кайрылыңыз."));
  }
 }catch(e){host.replaceChildren(node("div","empty",e.message))}
}
$("adminNav").onclick=async()=>{await loadAdminPanel();show("adminView","Управление")};
if(initData){loadAccounts();loadAdminPanel()}else $("accountList").replaceChildren(node("div","empty","Откройте это приложение из Telegram, используя аккаунт администратора."));


async function exportChatCSV(chat){
 const button=$("exportChat");button.disabled=true;
 try{
  const response=await fetch("/api/export?chat_id="+encodeURIComponent(chat.id),{headers});
  if(!response.ok)throw Error("Не удалось экспортировать архив: "+response.status);
  const blob=await response.blob(),url=URL.createObjectURL(blob),link=document.createElement("a");
  link.href=url;link.download="whos-chat-"+chat.id+".csv";document.body.append(link);link.click();link.remove();URL.revokeObjectURL(url);
 }catch(e){alert(e.message)}finally{button.disabled=false}
}
