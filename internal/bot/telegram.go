package bot

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"mahjong/internal/models"
	"mahjong/internal/services"
	"mahjong/pkg/db"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"gorm.io/gorm"
)

// Bot 全域 Telegram Bot 實例
var Bot *tgbotapi.BotAPI

// StartTelegramBot 啟動 Telegram Bot 並開始監聽訊息
func StartTelegramBot() {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" || token == "YOUR_TELEGRAM_BOT_TOKEN_HERE" {
		log.Println("[Telegram] 未設定 TELEGRAM_BOT_TOKEN，跳過 Bot 啟動")
		return
	}

	// 註冊管理員警報回呼（避免循環匯入）
	services.AdminAlertFunc = SendAdminAlert

	var err error
	Bot, err = tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Printf("[Telegram] Bot 初始化失敗: %v", err)
		return
	}

	Bot.Debug = false
	log.Printf("[Telegram] 已授權為 @%s", Bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := Bot.GetUpdatesChan(u)

	for update := range updates {
		if update.CallbackQuery != nil {
			handleCallbackQuery(update.CallbackQuery)
			continue
		}
		if update.Message == nil {
			continue
		}
		handleMessage(update.Message)
	}
}

// handleCallbackQuery 捕捉內聯鍵盤的點擊事件
func handleCallbackQuery(query *tgbotapi.CallbackQuery) {
	data := query.Data
	if strings.HasPrefix(data, "withdraw_confirm_") {
		amountStr := strings.TrimPrefix(data, "withdraw_confirm_")
		amount, err := strconv.ParseFloat(amountStr, 64)
		if err != nil {
			Bot.Request(tgbotapi.NewCallback(query.ID, "無效的提款金額！"))
			return
		}

		postgresDB := db.GetDB()
		var user models.User
		username := fmt.Sprintf("tg%d", query.From.ID)
		if err := postgresDB.Where("username = ?", username).First(&user).Error; err != nil {
			Bot.Request(tgbotapi.NewCallback(query.ID, "找不到用戶！"))
			return
		}

		if user.BoundTronAddress == "" {
			Bot.Request(tgbotapi.NewCallback(query.ID, "尚未綁定出金地址！"))
			return
		}

		if user.ChipBalance < amount {
			Bot.Request(tgbotapi.NewCallback(query.ID, "泥碼餘額不足！"))
			return
		}

		// 處理提款請求
		withdrawErr := services.ProcessWithdrawalRequest(postgresDB, user.ID, amount, user.BoundTronAddress)
		
		msg := tgbotapi.NewMessage(query.Message.Chat.ID, "")
		if withdrawErr != nil {
			msg.Text = fmt.Sprintf("❌ 提水失敗：%v", withdrawErr)
			Bot.Request(tgbotapi.NewCallback(query.ID, "提款失敗"))
		} else {
			msg.Text = fmt.Sprintf("✅ 成功申請提水 `%.2f` USDT 至 `%s`！\n(系統預計在 3 分鐘內派發)", amount, user.BoundTronAddress)
			msg.ParseMode = "Markdown"
			// 更新舊訊息，移除按鈕
			edit := tgbotapi.NewEditMessageText(query.Message.Chat.ID, query.Message.MessageID, "✅ *提款申請已送出*")
			edit.ParseMode = "Markdown"
			Bot.Send(edit)
			Bot.Request(tgbotapi.NewCallback(query.ID, "提款處理中"))
		}
		Bot.Send(msg)
	} else if data == "withdraw_cancel" {
		edit := tgbotapi.NewEditMessageText(query.Message.Chat.ID, query.Message.MessageID, "❌ *已取消提款操作*")
		edit.ParseMode = "Markdown"
		Bot.Send(edit)
		Bot.Request(tgbotapi.NewCallback(query.ID, "取消提款"))
	}
}

// SendAdminAlert 透過 Telegram 向管理員發送系統警報
func SendAdminAlert(message string) {
	if Bot == nil {
		return
	}

	adminIDStr := os.Getenv("ADMIN_TELEGRAM_ID")
	if adminIDStr == "" {
		return
	}

	var adminID int64
	fmt.Sscanf(adminIDStr, "%d", &adminID)
	if adminID == 0 {
		return
	}

	msg := tgbotapi.NewMessage(adminID, "🚨 **[系統警報]**\n\n"+message)
	msg.ParseMode = "Markdown"

	_, err := Bot.Send(msg)
	if err != nil {
		log.Printf("[Telegram] 發送管理員警報失敗: %v", err)
	}
}

// handleMessage 處理使用者傳入的訊息
func handleMessage(msg *tgbotapi.Message) {
	chatID := msg.Chat.ID
	text := msg.Text
	tgUser := msg.From

	// 常駐鍵盤選單
	keyboard := tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🎮 即刻開波"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("💰 入水與戶口"),
			tgbotapi.NewKeyboardButton("💳 綁定入水地址"),
			tgbotapi.NewKeyboardButton("💸 撳錢"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🔗 搵兄弟"),
		),
	)

	responseMsg := tgbotapi.NewMessage(chatID, "")
	responseMsg.ReplyMarkup = keyboard

	postgresDB := db.GetDB()
	var user models.User
	username := fmt.Sprintf("tg%d", tgUser.ID)

	err := postgresDB.Where("username = ?", username).First(&user).Error
	if err == gorm.ErrRecordNotFound {
		user = models.User{
			Username:    username,
			ChipBalance: 0,
		}

		// 解析推薦連結 `/start 1234`
		if strings.HasPrefix(text, "/start ") {
			refCode := strings.TrimPrefix(text, "/start ")
			var referrer models.User
			if err := postgresDB.Where("id = ?", refCode).First(&referrer).Error; err == nil {
				user.ReferrerID = &referrer.ID
			}
		}

		postgresDB.Create(&user)
	}

	switch {
	case strings.HasPrefix(text, "/start"):
		responseMsg.Text = fmt.Sprintf(
			"🔥 歡迎嚟到「朱古力茶餐廳」 🀄, %s!\n\n賽博旺角，勝者為王。請揀下方選單開始：",
			tgUser.FirstName,
		)

	case text == "🎮 即刻開波":
		webAppURL := os.Getenv("WEBAPP_URL")
		if webAppURL == "" {
			webAppURL = "https://your-domain.com"
		}

		inlineKeyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.InlineKeyboardButton{
					Text: "點擊進入遊戲大廳",
					URL:  &webAppURL,
				},
			),
		)
		responseMsg.Text = "準備好大殺四方未？點擊下方按鈕即刻開波："
		responseMsg.ReplyMarkup = inlineKeyboard

	case text == "💰 入水與戶口":
		// 動態為用戶產生專屬入金地址
		if user.DepositAddress == "" {
			newAddr, newPriv, err := services.GenerateTronKeypair()
			if err == nil && newAddr != "" {
				user.DepositAddress = newAddr
				user.DepositPrivateKey = newPriv
				postgresDB.Save(&user)
			}
		}

		companyAddr := user.DepositAddress
		if companyAddr == "" {
			companyAddr = "（伺服器配置錯誤，無法產生地址）"
		}

		boundAddr := user.BoundTronAddress
		if boundAddr == "" {
			boundAddr = "尚未綁定（請貼上您的 TRC-20 地址綁定）"
		}
		responseMsg.Text = fmt.Sprintf(
			"🏦 **戶口資訊**\n\n"+
				"您目前的泥碼餘額為： `%.2f`\n\n"+
				"您的綁定出金地址：`%s`\n\n"+
				"📥 **您專屬的入水地址（自動上分，僅限 TRC-20 USDT）**：\n`%s`\n\n"+
				"*(請直接透過交易所發送 USDT 至上方您的專屬入金地址，系統將自動偵測並為您加分！)*",
			user.ChipBalance, boundAddr, companyAddr,
		)
		responseMsg.ParseMode = "Markdown"

	case text == "💳 綁定出金地址":
		responseMsg.Text = "要綁定您的 TRC-20 錢包收款地址？不需要任何指令！\n\n" +
			"👉 **請直接將您的 TRC-20 錢包地址貼上並發送給我**\n\n" +
			"*(地址格式為 'T' 開頭，34 字元)*"
		responseMsg.ParseMode = "Markdown"

	case text == "💸 撳錢":
		responseMsg.Text = "要撳錢？不需要複雜的指令！\n\n" +
			"👉 **請直接輸入您想提款的金額（例如：50）並發送給我**\n\n" +
			"*(注意：出金將扣除鏈上預估 Gas + 2 USDT 平台服務費)*"
		responseMsg.ParseMode = "Markdown"

	case text == "🔗 搵兄弟":
		botName := Bot.Self.UserName
		link := fmt.Sprintf("https://t.me/%s?start=%d", botName, user.ID)
		responseMsg.Text = fmt.Sprintf(
			"🤝 **搵兄弟（裂變分銷）**\n\n"+
				"叫埋班兄弟入嚟玩，您將獲得佢哋每局對戰 **抽水中的佣金回饋**！\n\n"+
				"👇 您的專屬邀請碼：\n`%s`\n\n"+
				"兄弟透過此連結啟動機器人，即刻成為您的下線。",
			link,
		)
		responseMsg.ParseMode = "Markdown"

	default:
		// 模糊/隱式語意解析
		// 1. 是否為 TRC-20 地址 (長度 34，'T' 開頭)
		if len(text) == 34 && strings.HasPrefix(text, "T") {
			user.BoundTronAddress = text
			postgresDB.Save(&user)
			responseMsg.Text = fmt.Sprintf("✅ 成功綁定您的出金地址為 `%s`！未來提款將只能發送到此地址。", text)
			responseMsg.ParseMode = "Markdown"
		} else if amount, err := strconv.ParseFloat(text, 64); err == nil && amount > 0 {
			// 2. 是否為純數字提款請求
			if user.BoundTronAddress == "" {
				responseMsg.Text = "❌ 出錯：請先綁定您的出金地址！您只需直接貼上地址即可綁定。"
			} else if amount > user.ChipBalance {
				responseMsg.Text = fmt.Sprintf("❌ 出錯：泥碼餘額不足！您只有 %.2f，但要求提水 %.2f", user.ChipBalance, amount)
			} else {
				// 產生內聯確認按鈕
				inlineKeyboard := tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(
						tgbotapi.NewInlineKeyboardButtonData("✅ 確認提款", fmt.Sprintf("withdraw_confirm_%.2f", amount)),
						tgbotapi.NewInlineKeyboardButtonData("❌ 取消", "withdraw_cancel"),
					),
				)
				responseMsg.Text = fmt.Sprintf("⚠️ **提水確認**\n\n即將提款 **%.2f USDT** 至您的綁定地址：\n`%s`\n\n是否確認？", amount, user.BoundTronAddress)
				responseMsg.ParseMode = "Markdown"
				responseMsg.ReplyMarkup = inlineKeyboard
			}
		} else {
			responseMsg.Text = "唔識聽！請使用下方選單操作 👇\n\n*(如果您想出金，直接輸入提水金額；如果想綁定出金錢包，直接貼上 TRC-20 地址)*"
			responseMsg.ParseMode = "Markdown"
		}
	}

	if _, err := Bot.Send(responseMsg); err != nil {
		log.Printf("[Telegram] 發送訊息失敗: %v", err)
	}
}
