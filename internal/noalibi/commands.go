package noalibi

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func handleCommandMessage(
	ctx context.Context,
	b *bot.Bot,
	msg *models.Message,
	store *MessageStore,
	access *AccessControl,
	webPublicURL string,
	webToken string,
) {
	if msg == nil || msg.From == nil {
		return
	}

	text := strings.TrimSpace(msg.Text)
if text == "" {
    return
}

if text == "Как работает бот?" {
    sendNotification(ctx, b, msg.Chat.ID, howItWorksText())
    return
}

if !strings.HasPrefix(text, "/") {
    return
}

	parts := strings.Fields(text)
	if len(parts) == 0 {
		return
	}

	userID := msg.From.ID
	isAdmin := access.IsAdmin(userID)

	if err := store.UpsertSubscriber(
		ctx,
		userID,
		msg.From.Username,
		fullName(msg.From),
		isAdmin,
		userID,
	); err != nil {
		log.Printf("failed to upsert subscriber %d: %v", userID, err)
	}

	command := normalizeCommand(parts[0])
	args := parts[1:]

	// Старт жана реферал системасы
	if command == "/start" {
		// Реферал шилтемеси: /start ref_USER_ID
		if len(args) > 0 && strings.HasPrefix(args[0], "ref_") {
			inviterIDStr := strings.TrimPrefix(args[0], "ref_")
			inviterID, err := strconv.ParseInt(inviterIDStr, 10, 64)

			if err != nil || inviterID <= 0 {
				log.Printf("invalid referral payload from user %d", userID)
			} else if inviterID != userID {
				if _, err := store.RegisterReferral(ctx, inviterID, userID); err != nil {
					log.Printf(
						"failed to register referral: inviter=%d invited=%d: %v",
						inviterID,
						userID,
						err,
					)
				}
			}
		}

						startText := guestStartText()
		if isAdmin {
			startText = adminStartText()
		}

		photo, err := os.ReadFile(
			"assets/file_00000000c32c8210846965c4126c80c7.png",
		)
		if err != nil {
			log.Printf("failed to read start photo: %v", err)

			_, sendErr := b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID:      msg.Chat.ID,
				Text:        startText,
				ParseMode:   models.ParseModeHTML,
				ReplyMarkup: mainMenu(),
			})
			if sendErr != nil {
				log.Printf("failed to send start text: %v", sendErr)
			}

			return
		}

		photoCtx, cancel := context.WithTimeout(ctx, 60*time.Second)

		_, err = b.SendPhoto(photoCtx, &bot.SendPhotoParams{
			ChatID: msg.Chat.ID,
			Photo: &models.InputFileUpload{
				Filename: "start.png",
				Data:     bytes.NewReader(photo),
			},
			Caption:     startText,
			ParseMode:   models.ParseModeHTML,
			ReplyMarkup: mainMenu(),
		})
		cancel()

		if err != nil {
			log.Printf("failed to send start photo, trying text: %v", err)

			_, sendErr := b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID:      msg.Chat.ID,
				Text:        startText,
				ParseMode:   models.ParseModeHTML,
				ReplyMarkup: mainMenu(),
			})
			if sendErr != nil {
				log.Printf("failed to send start text: %v", sendErr)
			}
		}

		return
	}

	// Реферал шилтемеси бардык колдонуучуларга жеткиликтүү.
	if command == "/referral" {
		handleReferralCommand(ctx, b, userID)
		return
	}

		// Личный кабинет — доступен всем пользователям.
	if command == "/cabinet" {
		info, found, err := store.GetSubscriberAccountInfo(ctx, userID)
		if err != nil {
			log.Printf("GetSubscriberAccountInfo: %v", err)
			sendNotification(ctx, b, userID,
				"Не удалось загрузить личный кабинет. Попробуйте позже.")
			return
		}

		if !found {
			sendNotification(ctx, b, userID,
				"Аккаунт не найден. Нажмите /start.")
			return
		}

		businessStatus := "Не подключён"
		if info.BusinessConnected {
			businessStatus = "Подключён ✅"
		}

		accessStatus := "Нет активной подписки"
		if info.SubscriptionUntil != nil && info.SubscriptionUntil.After(time.Now()) {
			accessStatus = "Premium до " + info.SubscriptionUntil.Format("02.01.2006") + " ✅"
		} else if info.TrialEndsAt != nil && info.TrialEndsAt.After(time.Now()) {
			accessStatus = "Тестовый доступ до " + info.TrialEndsAt.Format("02.01.2006") + " ✅"
		} else if info.ReferralBonusUntil != nil && info.ReferralBonusUntil.After(time.Now()) {
			accessStatus = "Бонусный доступ до " + info.ReferralBonusUntil.Format("02.01.2006") + " ✅"
		}
		accountText := fmt.Sprintf(
			"👤 <b>Личный кабинет</b>\n\n"+
				"🆔 ID: <code>%d</code>\n"+
				"🔌 Telegram Business: %s\n"+
				"🔓 Доступ: %s",
			info.UserID,
			businessStatus,
			accessStatus,
		)

		sendNotification(ctx, b, userID, accountText)
		return
	}

	// История бонусов — доступна всем пользователям.
	if command == "/bonuses" {
		stats, err := store.GetReferralStats(ctx, userID)
		if err != nil {
			log.Printf("GetReferralStats: %v", err)
			sendNotification(ctx, b, userID,
				"Не удалось загрузить историю бонусов.")
			return
		}

		bonusText := fmt.Sprintf(
			"🎁 <b>История бонусов</b>\n\n"+
				"👥 Приглашено: <b>%d</b>\n"+
				"🔌 Подключили Telegram Business: <b>%d</b>\n"+
				"🎉 Начислено бонусов: <b>%d</b>\n",
			stats.TotalInvited,
			stats.Connected,
			stats.BonusesGiven,
		)

		if stats.BonusUntil != nil {
			bonusText += "\n⏳ Бонус действует до: " +
				stats.BonusUntil.Local().Format("02.01.2006 15:04")
		}

		if len(stats.History) > 0 {
			bonusText += "\n\n📋 <b>Последние приглашения:</b>\n"

			for _, item := range stats.History {
				name := item.InvitedName
				if name == "" {
					name = fmt.Sprintf("ID %d", item.InvitedUserID)
				}

				status := "Ожидает подключения"
				if item.BonusGranted {
					status = "Бонус начислен ✅"
				} else if item.ConnectedAt != nil {
					status = "Подключён"
				}

				bonusText += fmt.Sprintf(
					"• %s — %s\n",
					escapeHTML(name),
					status,
				)
			}
		} else {
			bonusText += "\n\nПока приглашений нет."
		}

		sendNotification(ctx, b, userID, bonusText)
		return
	}
	// Администратор эмес колдонуучулар үчүн чектөө
if !isAdmin {
    sendNotification(ctx, b, userID, guestRestrictedText())
    return
}

	// Администратор командалары
	switch command {
	case "/help":
		sendNotification(ctx, b, userID, adminHelpText())

	case "/stats":
		handleStatsCommand(ctx, b, store, userID)

	case "/web":
		handleWebCommand(ctx, b, userID, webPublicURL, webToken)

	case "/chats":
		handleChatsCommand(ctx, b, store, userID, args)

	case "/history":
		handleHistoryCommand(ctx, b, store, userID, args)

	case "/media":
		handleMediaCommand(ctx, b, store, userID, args)

	default:
		sendNotification(
			ctx,
			b,
			userID,
			fmt.Sprintf("%s Неизвестная команда. Нажми /help", botStyle.Warn),
		)
	}
}


func handleReferralCommand(
	ctx context.Context,
	b *bot.Bot,
	userID int64,
) {
	me, err := b.GetMe(ctx)
	if err != nil {
		log.Printf("failed to get bot info: %v", err)
		sendNotification(ctx, b, userID, "Не удалось создать реферальную ссылку.")
		return
	}

	if me.Username == "" {
		sendNotification(ctx, b, userID, "Не удалось определить имя бота.")
		return
	}

	referralLink := fmt.Sprintf(
		"https://t.me/%s?start=ref_%d",
		me.Username,
		userID,
	)

	shareText := "🎁 Приглашай друзей в NO ALIBI!"
	shareURL := "https://t.me/share/url?url=" +
		url.QueryEscape(referralLink) +
		"&text=" + url.QueryEscape(shareText)

	messageText := fmt.Sprintf(
		"👥 <b>Приглашение друзей</b>\n\n"+
			"🎁 Приглашайте друзей и получайте бонус "+
			"за каждого приглашённого друга!\n\n"+
			"🔗 <b>Ваша персональная ссылка:</b>\n"+
			"<code>%s</code>",
		escapeHTML(referralLink),
	)

	keyboard := &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{
					Text: "📋 Скопировать ссылку",
					CopyText: &models.CopyTextButton{
                        Text: referralLink,
                    },
				},
			},
			{
				{
					Text: "📤 Поделиться ссылкой",
					URL:  shareURL,
				},
			},
		},
	}

	_, err = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      userID,
		Text:        messageText,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: keyboard,
	})
	if err != nil {
		log.Printf("failed to send referral message: %v", err)
	}
}


func handleChatsCommand(
	ctx context.Context,
	b *bot.Bot,
	store *MessageStore,
	actorUserID int64,
	args []string,
) {
	limit := 20
	if len(args) > 0 {
		parsed, err := strconv.Atoi(args[0])
		if err != nil || parsed <= 0 {
			sendNotification(ctx, b, actorUserID, "Использование: <code>/chats [limit]</code>")
			return
		}
		limit = parsed
	}

	conversations, err := store.ListConversations(ctx, limit)
	if err != nil {
		sendNotification(ctx, b, actorUserID, fmt.Sprintf("%s Ошибка чтения диалогов: <code>%s</code>", botStyle.Warn, escapeHTML(err.Error())))
		return
	}
	if len(conversations) == 0 {
		sendNotification(ctx, b, actorUserID, fmt.Sprintf("%s Диалогов в архиве пока нет.", botStyle.Chats))
		return
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("%s <b>Диалоги в архиве</b>\n", botStyle.Chats))
	builder.WriteString("━━━━━━━━━━━━━━━\n")
	builder.WriteString(fmt.Sprintf("Показано: <b>%d</b>\n\n", len(conversations)))

	for _, conv := range conversations {
		builder.WriteString(fmt.Sprintf(
			"<b>#%d</b> %s\n"+
				"Chat ID: <code>%d</code>\n"+
				"Сообщений: <b>%d</b> | Медиа: <b>%d</b>\n"+
				"Обновлено: <code>%s</code>\n",
			conv.ID,
			escapeHTML(conv.ChatTitle),
			conv.ChatID,
			conv.MessageCount,
			conv.MediaCount,
			formatTimePtr(conv.LastMessageAt),
		))
		if conv.LastPreview != "" {
			builder.WriteString(fmt.Sprintf("Последнее: <i>%s</i>\n", escapeHTML(conv.LastPreview)))
		}
		builder.WriteString(fmt.Sprintf(
			"<code>/history %d 30</code>  <code>/media %d 10</code>\n",
			conv.ID,
			conv.ID,
		))
		builder.WriteString("━━━━━━━━━━━━━━━\n")
	}

	sendLongNotification(ctx, b, actorUserID, builder.String())
}

func handleHistoryCommand(
	ctx context.Context,
	b *bot.Bot,
	store *MessageStore,
	actorUserID int64,
	args []string,
) {
	if len(args) == 0 {
		sendNotification(ctx, b, actorUserID, "Использование: <code>/history &lt;conversation_id&gt; [limit]</code>")
		return
	}

	conversationID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || conversationID <= 0 {
		sendNotification(ctx, b, actorUserID, "conversation_id должен быть положительным числом")
		return
	}

	limit := 30
	if len(args) > 1 {
		parsed, err := strconv.Atoi(args[1])
		if err != nil || parsed <= 0 {
			sendNotification(ctx, b, actorUserID, "limit должен быть положительным числом")
			return
		}
		limit = parsed
	}

	conversation, found, err := store.ConversationByID(ctx, conversationID)
	if err != nil {
		sendNotification(ctx, b, actorUserID, fmt.Sprintf("%s Ошибка чтения диалога: <code>%s</code>", botStyle.Warn, escapeHTML(err.Error())))
		return
	}
	if !found {
		sendNotification(ctx, b, actorUserID, "Диалог не найден")
		return
	}

	history, err := store.HistoryByConversation(ctx, conversationID, limit)
	if err != nil {
		sendNotification(ctx, b, actorUserID, fmt.Sprintf("%s Ошибка чтения истории: <code>%s</code>", botStyle.Warn, escapeHTML(err.Error())))
		return
	}
	if len(history) == 0 {
		sendNotification(ctx, b, actorUserID, "В этом диалоге пока нет сообщений")
		return
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf(
		"%s <b>История #%d</b> %s\n━━━━━━━━━━━━━━━\n",
		botStyle.Doc,
		conversation.ID,
		escapeHTML(conversation.ChatTitle),
	))
	builder.WriteString(fmt.Sprintf(
		"Сообщений в диалоге: <b>%d</b> | Показано: <b>%d</b>\n",
		conversation.MessageCount,
		len(history),
	))
	builder.WriteString("━━━━━━━━━━━━━━━\n")

	for _, item := range history {
		builder.WriteString(fmt.Sprintf(
			"🕒 <code>%s</code>  <b>%s</b>  <code>#%d</code>\n",
			item.MessageDate.Local().Format("02.01 15:04"),
			escapeHTML(storedSender(item)),
			item.MessageID,
		))

		if item.IsDeleted {
			builder.WriteString("<i>Удалено</i>\n")
		}
		if item.EditedAt != nil {
			builder.WriteString("<i>Редактировалось</i>\n")
		}
		if item.Text != "" {
			builder.WriteString(escapeHTML(item.Text))
			builder.WriteString("\n")
		}
		if item.Caption != "" {
			builder.WriteString("📌 ")
			builder.WriteString(escapeHTML(item.Caption))
			builder.WriteString("\n")
		}
		if item.MediaType != "" {
			builder.WriteString("📎 ")
			builder.WriteString(escapeHTML(mediaTypeLabel(item.MediaType)))
			builder.WriteString("\n")
		}
		if item.ReplyToMessageID > 0 {
			builder.WriteString(fmt.Sprintf("↪️ reply to <code>#%d</code>\n", item.ReplyToMessageID))
		}
		builder.WriteString("━━━━━━━━━━━━━━━\n")
	}

	sendLongNotification(ctx, b, actorUserID, builder.String())
}

func handleMediaCommand(
	ctx context.Context,
	b *bot.Bot,
	store *MessageStore,
	actorUserID int64,
	args []string,
) {
	if len(args) == 0 {
		sendNotification(ctx, b, actorUserID, "Использование: <code>/media &lt;conversation_id&gt; [limit]</code>")
		return
	}

	conversationID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || conversationID <= 0 {
		sendNotification(ctx, b, actorUserID, "conversation_id должен быть положительным числом")
		return
	}

	limit := 10
	if len(args) > 1 {
		parsed, err := strconv.Atoi(args[1])
		if err != nil || parsed <= 0 {
			sendNotification(ctx, b, actorUserID, "limit должен быть положительным числом")
			return
		}
		limit = parsed
	}

	conversation, found, err := store.ConversationByID(ctx, conversationID)
	if err != nil {
		sendNotification(ctx, b, actorUserID, fmt.Sprintf("%s Ошибка чтения диалога: <code>%s</code>", botStyle.Warn, escapeHTML(err.Error())))
		return
	}
	if !found {
		sendNotification(ctx, b, actorUserID, "Диалог не найден")
		return
	}

	items, err := store.MediaByConversation(ctx, conversationID, limit)
	if err != nil {
		sendNotification(ctx, b, actorUserID, fmt.Sprintf("%s Ошибка чтения медиа: <code>%s</code>", botStyle.Warn, escapeHTML(err.Error())))
		return
	}
	if len(items) == 0 {
		sendNotification(ctx, b, actorUserID, "В этом диалоге нет медиа")
		return
	}

	sendNotification(
		ctx,
		b,
		actorUserID,
		fmt.Sprintf(
			"%s <b>Медиа архив #%d</b> %s\nПоказано: <b>%d</b>",
			botStyle.Media,
			conversation.ID,
			escapeHTML(conversation.ChatTitle),
			len(items),
		),
	)

	for _, item := range items {
		prefix := fmt.Sprintf(
			"<b>#%d</b> • <code>#%d</code>\n<code>%s</code> • %s",
			conversation.ID,
			item.MessageID,
			item.MessageDate.Local().Format("02.01.2006 15:04"),
			escapeHTML(storedSender(item)),
		)

		if err := sendStoredMedia(ctx, b, actorUserID, item, prefix); err != nil {
			sendNotification(
				ctx,
				b,
				actorUserID,
				fmt.Sprintf(
					"%s Ошибка отправки медиа #<code>%d</code>: <code>%s</code>",
					botStyle.Warn,
					item.MessageID,
					escapeHTML(err.Error()),
				),
			)
		}
	}
}

func adminStartText() string {
	return strings.TrimSpace(fmt.Sprintf(
		`%s <b>Control Center</b>
━━━━━━━━━━━━━━━
%s Ты вошёл как <b>администратор</b>.
Используй /help для списка команд.`,
		botStyle.Shield,
		botStyle.Check,
	))
}

func guestStartText() string {
	return strings.TrimSpace(`
<tg-emoji emoji-id="5413694143601842851">👋</tg-emoji> <b>Добро пожаловать!</b>

🕵️‍♂️ <b>Этот бот создан, чтобы помогать вам в переписке.</b>

<i>Возможности бота:
• Моментально пришлёт уведомление, если ваш собеседник изменит или удалит сообщение <tg-emoji emoji-id="5458603043203327669">🔔</tg-emoji>
• Умеет скачивать файлы с таймером: фото/видео/голосовые/кружки <tg-emoji emoji-id="5285439518130857782">⏳</tg-emoji></i>

<tg-emoji emoji-id="5382187118216879236">❓</tg-emoji> <b>Подключить бот:</b>

<blockquote><tg-emoji emoji-id="5382322671679708881">1️⃣</tg-emoji> Нажмите кнопку «<tg-emoji emoji-id="5082539494926713909">🟢</tg-emoji> Подключить»
<tg-emoji emoji-id="5381990043642502553">2️⃣</tg-emoji> Выберите «Автоматизация чатов» и напишите в поле для ввода: @NoAlibiArchiveBot</blockquote>

<tg-emoji emoji-id="5197288647275071607">🛡️</tg-emoji> <b>NO ALIBI — переписка под контролем.</b>
`)
}

func guestRestrictedText() string {
	return fmt.Sprintf(
		`%s <b>Доступ ограничен</b>

Доступные команды:
<code>/start</code> — главное меню
<code>/referral</code> — пригласить друга
<code>/cabinet</code> — личный кабинет
<code>/bonuses</code> — история бонусов`,
		botStyle.Lock,
	)
}

func adminHelpText() string {
	return strings.TrimSpace(fmt.Sprintf(
		`%s <b>Команды архива</b>
━━━━━━━━━━━━━━━
<code>/start</code> - приветствие и статус доступа
<code>/stats</code> - общая статистика БД
<code>/web</code> - ссылка на веб-интерфейс
<code>/chats [limit]</code> - список диалогов
<code>/history &lt;conversation_id&gt; [limit]</code> - история сообщений
<code>/media &lt;conversation_id&gt; [limit]</code> - последние фото/видео/файлы

Пример:
<code>/chats 20</code>
<code>/history 3 50</code>
<code>/media 3 10</code>`,
		botStyle.Spark,
	))
}

func normalizeCommand(raw string) string {
	cmd := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(cmd, "@"); i > 0 {
		cmd = cmd[:i]
	}
	return cmd
}

func storedSender(item StoredMessage) string {
	if item.IsOwner {
		return "Вы"
	}
	if item.FromUsername != "" {
		return "@" + item.FromUsername
	}
	if item.FromName != "" {
		return item.FromName
	}
	if item.FromUserID != 0 {
		return fmt.Sprintf("User %d", item.FromUserID)
	}
	return "Unknown"
}

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return "n/a"
	}
	return t.Local().Format("02.01.2006 15:04")
}

func mainMenu() *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{
					Text:              "🔌 Подключить",
					IconCustomEmojiID: "5082539494926713909",
					Style:             "success",
					URL:               "tg://settings/edit?highlight=edit/chat-automation",
				},
			},
			{
				{
					Text:              "🎬 Демонстрация работы бота",
					IconCustomEmojiID: "5418133868475587618",
					Style:             "primary",
					CallbackData:      "demo",
				},
			},
		},
	}
}
func handleStatsCommand(
	ctx context.Context,
	b *bot.Bot,
	store *MessageStore,
	userID int64,
) {
	messages, err := store.Count(ctx)
	if err != nil {
		log.Printf("Count: %v", err)
		sendNotification(ctx, b, userID, "Не удалось получить статистику сообщений.")
		return
	}

	conversations, err := store.CountConversations(ctx)
	if err != nil {
		log.Printf("CountConversations: %v", err)
		sendNotification(ctx, b, userID, "Не удалось получить статистику диалогов.")
		return
	}

	statsText := fmt.Sprintf(
		"📊 <b>Статистика NO ALIBI</b>\n\n"+
			"💬 Сообщений в архиве: <b>%d</b>\n"+
			"🗂 Диалогов в архиве: <b>%d</b>",
		messages,
		conversations,
	)

	sendNotification(ctx, b, userID, statsText)
}

func handleWebCommand(
	ctx context.Context,
	b *bot.Bot,
	userID int64,
	webPublicURL string,
	webToken string,
) {
	base := strings.TrimSpace(webPublicURL)
	token := strings.TrimSpace(webToken)
	if base == "" || token == "" {
		sendNotification(ctx, b, userID, "⚠️ Веб-архив не настроен. Обратитесь к администратору.")
		return
	}
	separator := "?"
	if strings.Contains(base, "?") {
		separator = "&"
	}
	loginURL := base + separator + "token=" + url.QueryEscape(token)
	sendNotification(ctx, b, userID, fmt.Sprintf(
		"🌐 <b>Веб-интерфейс NO ALIBI</b>\n\nСсылка для входа:\n%s",
		escapeHTML(loginURL),
	))
}
func sendHowItWorksKeyboard(
	ctx context.Context,
	b *bot.Bot,
	chatID int64,
) {
	keyboard := &models.ReplyKeyboardMarkup{
		Keyboard: [][]models.KeyboardButton{
			{
				{
					Text:              "Бот кантип иштейт?",
					IconCustomEmojiID: "5444965061749644170",
					Style:             "primary",
				},
			},
		},
		ResizeKeyboard: true,
		IsPersistent:   true,
	}

	_, err := b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        "🕵️ Посмотрите, как работает NO ALIBI:",
		ReplyMarkup: keyboard,
	})
	if err != nil {
		log.Printf("failed to send how-it-works keyboard: %v", err)
	}
}
func howItWorksText() string {
	return strings.TrimSpace(\`
<b>Как работает NO ALIBI?</b>

1. 🔌 Нажмите «Подключить» и добавьте бота в настройках Telegram Business, выдав необходимые разрешения.

2. 💬 После подключения бот сохраняет только новые сообщения, которые Telegram передаёт через Business API.

3. ✏️ При редактировании бот фиксирует изменение и уведомляет вас. Содержимое доступно при активном доступе.

4. 🗑 При удалении бот сохраняет доступную копию и отправляет уведомление. Просмотр содержимого требует активного доступа.

5. ⏳ Защищённые исчезающие фото и видео могут сохраниться только при ответе на них и только если Telegram разрешает получить файл.

6. 🔔 Сервер принимает доступные обновления, даже когда вы офлайн.

<b>Важно:</b> сообщения до подключения или не переданные Telegram через Business API восстановить нельзя.
\`)
}
