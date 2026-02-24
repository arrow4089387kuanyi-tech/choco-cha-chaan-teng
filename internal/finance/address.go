package finance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	"mahjong/internal/models"
)

// GetOrDeriveDepositAddress 取得或衍生使用者的專屬入金地址
// 註：在沒有 HD Wallet 主私鑰的情況下，這裡使用 COMPANY_TRON_ADDRESS 加上 UserID 進行 Hash
// 來「模擬」衍生出一個獨一無二的字串。在正式生產環境中，必須替換為真正的 TRON 衍生邏輯 (例如 BIP44)。
func GetOrDeriveDepositAddress(user *models.User) string {
	if user.DepositAddress != "" {
		return user.DepositAddress
	}

	companyAddress := os.Getenv("COMPANY_TRON_ADDRESS")
	if companyAddress == "" {
		// 防錯：若未設定，給予一個假地址以利測試
		companyAddress = "TRqAxxxxxxxxxxxxxxxxxxxxxxx" 
	}

	// 模擬衍生：使用 SHA-256 雜湊 (COMPANY_ADDRESS + UserID) 的前 20 byte (40 個 hex 字元)，
	// 並加上 TRX 地址慣用的 'T' 開頭，湊成一個長度看似合理的假地址。
	data := fmt.Sprintf("%s-%d", companyAddress, user.ID)
	hash := sha256.Sum256([]byte(data))
	hexString := hex.EncodeToString(hash[:])

	// TRON 地址通常為 34 字元，以 'T' 開頭
	simulatedAddress := "T" + hexString[:33]

	return simulatedAddress
}
