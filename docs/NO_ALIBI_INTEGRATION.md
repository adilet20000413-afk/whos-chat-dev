# WHO'S CHAT + NO ALIBI: бир серверге интеграция

## Иштөө тартиби

1. Telegram бардык update'терди бир гана коомдук POST /telegram/webhook endpoint'ине жөнөтөт.
2. WHO'S CHAT X-Telegram-Bot-Api-Secret-Token башын текшерет.
3. WHO'S CHAT өзүнүн Business connection/message/edit/delete окуяларын иштетет.
4. Ошол эле update JSON internal/noalibi.Engine.HandleUpdate функциясына өткөрүлөт.
5. Engine ошол эле Bot API token менен NO ALIBI окуяларын иштетет. NO ALIBI экинчи webhook же polling ачпайт.

Telegram үчүн allowed_updates ичинде message, callback_query, business_connection, business_message, edited_business_message, deleted_business_messages камтылат.

## Маалымат базасы

Демейки конфигурация бир PostgreSQL базасын колдонот:
- WHO'S CHAT: public схемасы.
- NO ALIBI: NOALIBI_DB_SCHEMA (демейки noalibi) схемасы.

NOALIBI_DATABASE_URL өзүнчө PostgreSQL базасын атайын тандоо зарыл болгондо гана берилет. NOALIBI_WEBHOOK_SECRET, өзүнчө internal receiver же экинчи PostgreSQL service талап кылынбайт.

## WHO'S CHAT макулдук саясаты

- Business connection update келгенде sharing_enabled FALSE бойдон калат.
- Ээси /share менен гана макулдук берет.
- /stop_share макулдукту токтотот.
- Connection өчүрүлсө же окуу укугу алынса, архивдөө токтойт.
- Кайра туташканда мурдагы sharing_enabled гана сакталып калат; ал FALSE болсо автоматтык жанбайт.

## NO ALIBI укук саясаты

- Trial биринчи жолу активдүү Business connection болгондо trial_started_at IS NULL шартында берилет жана 48 саатка созулат.
- Кайра туташуу trial мөөнөтүн узартпайт.
- Реферал каттоо чакыруу payload'у аркылуу жасалат; бонус бизнес туташуу биринчи жолу активдешкенде бир жолу берилет. Азыр бонус 10 мүнөттүк тест маанисинде.
- Жазылууну root админ 7, 14, 21 же 30 күнгө кол менен активдештирет.
- Жазылуу жок кезде окуялар архивделет, бирок алардын мазмуну кулпуланат. Жазылуу ачылганда 30 күндүн ичиндеги мурда архивделген edit/delete/reply-backup окуялары колдонуучуга билдирилет.
- NO ALIBI веб-интерфейси кеминде 32 белгиден турган WEB_UI_TOKEN талап кылат. Токен конфигурацияланбаса, кирүү баарына жабык болот.

## 30 күндүк сактоо мөөнөтү

Ар бир окуя archived_at, ар бир медиа байты media_captured_at, ал эми билдирүү өзүнүн updated_at убактысы боюнча тазаланат. Демо видеолор архив таблицаларында сакталбайт жана тазалоого катышпайт.

## Production алдында текшерүү

Төмөнкү сценарийлер макулдук берген тест аккаунттарда сыналышы керек:
- жаңы Business connection'дан кийин архив автоматтык башталбайт;
- /share архивдөөнү баштайт, /stop_share токтотот, reconnect аны автоматтык күйгүзбөйт;
- кардар Mini App'ка активдүү entitlement менен кирет жана мөөнөтү бүткөндө API мазмунду бербейт;
- биринчи trial 48 саат, reconnect trial бербейт;
- referral payload NO ALIBIге жетет жана бонус бир гана жолу берилет;
- edit/delete мазмуну access жокто кулпуланат, жазылуу ачылганда соңку 30 күндөгү сакталган окуялар көрсөтүлөт;
- protected disappearing photo/video reply сценарийи Telegram уруксат бергенде гана иштейт;
- WEB_UI_TOKEN жок/алсыз болсо веб-архив ачылбайт;
- 30 күндүк retention билдирүү, окуя жана медиа жазууларын өзүнчө тазалайт.

Компиляция/CI өтүшү Telegram live integration текшерүүлөрүнүн ордун баспайт. Бул PR серверди жайгаштырбайт.
