# WHO'S CHAT

WHO'S CHAT — Telegram Business аккаунт ээлеринин ачык макулдугу менен иштеген жеке архивдин MVP негизи.

## Макулдашылган продукт
- Администратор үчүн бир Mini App.
- Үчкө чейин туташкан Telegram Business аккаунту.
- Ар бир аккаунт ээси ботту өзү туташтырат жана Telegram Business уруксаттарын өзү тандайт.
- Ээси ботко жеке чатта `/share` жазып архивдөөгө макулдук берет; `/stop_share` менен келечектеги сактоону токтотот.
- Администратор аккаунттарды өз-өзүнчө тандап, чаттар тизмесин жана билдирүүлөрдү көрөт.
- Ар бир аккаунттын маалыматтары өзүнчө account_id менен бөлүнөт.
- NO ALIBI бул репозиторийге кошулган эмес жана өзгөртүлбөйт.

## Telegram чектөөлөрү
Telegram Business Bot API ботко уруксат берилген жаңыртууларды гана берет. Туташканга чейинки бардык тарыхты жүктөө мүмкүн эмес. Бул MVP текстти, caption'ды жана медиа file_id'лерин сактайт; медиа файлдарды жүктөп көрсөтүү өзүнчө этапта кошулат. Ээси Telegram Business уруксаттарын каалаган убакта алып сала алат.

## Иштетүү
1. Доменге HTTPS орнотуңуз.
2. `.env.example` файлын `.env` кылып көчүрүңүз.
3. `BOT_TOKEN`, `WEBHOOK_SECRET`, `ADMIN_TELEGRAM_ID`, `DATABASE_URL` толтуруңуз. Сырсөздөрдү GitHub'га эч качан commit кылбаңыз.
4. `POSTGRES_PASSWORD` үчүн күчтүү сырсөз коюңуз.
5. `docker compose up --build -d` иштетиңиз. Сервер биринчи стартта `migrations/001_init.sql` миграциясын автоматтык аткарат.
6. Telegram'да BotFather аркылуу Business Mode'ду күйгүзүп, ботко HTTPS Mini App URL коюңуз.
7. Webhook каттоо үчүн сервер жеткиликтүү болгондо:
   `BOT_TOKEN=...` `WEBHOOK_SECRET=...` `PUBLIC_WEBHOOK_URL=https://your-domain/telegram/webhook` `sh scripts/set-webhook.sh`
8. Mini App'ты Telegram ичинен ачыңыз. Сервер `initData` кол тамгасын текшерип, `ADMIN_TELEGRAM_ID` менен салыштырат.

## Коопсуздук жана даярдык абалы
Бул — иштелип жаткан MVP, production-ready деп эсептелбейт. Домен, BotFather Business жөндөөлөрү, Mini App menu button, TLS, backup/retention, rate limiting, media proxy, consent UX, логдорду тазалоо жана интеграциялык тесттерди бүтүрүп, анан гана чыныгы аккаунттарга кошуңуз. Admin API Telegram Mini App initData HMAC текшерүүсүн колдонот; браузерден берилген Telegram ID header'ине ишенбейт.
