package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"sort"
	"strings"
)

// ValidateTelegramWebAppData 驗證 Telegram Web App 送來的 initData，防範偽造身分
func ValidateTelegramWebAppData(initData string) bool {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		return true // 如果伺服器沒設定 bot token，預設放行（主要針對本地開發環境）
	}

	if initData == "" {
		// DEV_MODE=true 或非 release 模式時，允許空的 initData（本地開發測試）
		if os.Getenv("GIN_MODE") != "release" || os.Getenv("DEV_MODE") == "true" {
			return true
		}
		return false
	}

	q, err := url.ParseQuery(initData)
	if err != nil {
		return false
	}

	hash := q.Get("hash")
	if hash == "" {
		return false
	}

	var keys []string
	for k := range q {
		if k != "hash" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var dataCheckString []string
	for _, k := range keys {
		dataCheckString = append(dataCheckString, k+"="+q.Get(k))
	}
	dataCheck := strings.Join(dataCheckString, "\n")

	secretKey := hmac.New(sha256.New, []byte("WebAppData"))
	secretKey.Write([]byte(token))

	mac := hmac.New(sha256.New, secretKey.Sum(nil))
	mac.Write([]byte(dataCheck))

	expectedHash := hex.EncodeToString(mac.Sum(nil))
	return expectedHash == hash
}
