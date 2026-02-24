package tron

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

const (
	// TronGridBaseURL TronGrid API 的基礎網址
	TronGridBaseURL = "https://api.trongrid.io"
	// USDTContract TRC-20 USDT 合約地址
	USDTContract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
)

// TRC20Transfer 代表 Tron 網路上的一筆代幣轉帳記錄
type TRC20Transfer struct {
	TransactionID string `json:"transaction_id"`
	TokenInfo     struct {
		Symbol   string `json:"symbol"`
		Address  string `json:"address"`
		Decimals int    `json:"decimals"`
	} `json:"token_info"`
	From  string `json:"from"`
	To    string `json:"to"`
	Value string `json:"value"`
}

// TronGridResponse TronGrid API 的回應結構
type TronGridResponse struct {
	Success bool            `json:"success"`
	Data    []TRC20Transfer `json:"data"`
}

// Client 與 TronGrid 互動的 HTTP 用戶端
type Client struct {
	HTTPClient *http.Client
	APIKey     string
	BaseURL    string
}

// NewClient 建立新的 TronGrid 用戶端
func NewClient() *Client {
	baseURL := os.Getenv("TRONGRID_BASE_URL")
	if baseURL == "" {
		baseURL = TronGridBaseURL
	}
	return &Client{
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
		APIKey:     os.Getenv("TRONGRID_API_KEY"),
		BaseURL:    baseURL,
	}
}

// GetRecentUSDTTransfers 取得指定帳戶的近期 TRC-20 USDT 轉帳記錄
func (c *Client) GetRecentUSDTTransfers(accountAddress string) ([]TRC20Transfer, error) {
	if accountAddress == "" {
		return nil, fmt.Errorf("帳戶地址不得為空")
	}

	url := fmt.Sprintf("%s/v1/accounts/%s/transactions/trc20?limit=20&contract_address=%s",
		c.BaseURL, accountAddress, USDTContract)

	body, err := c.doGet(url)
	if err != nil {
		return nil, err
	}

	var parsedResp TronGridResponse
	if err := json.Unmarshal(body, &parsedResp); err != nil {
		return nil, err
	}
	if !parsedResp.Success {
		return nil, fmt.Errorf("TronGrid 回傳失敗狀態")
	}
	return parsedResp.Data, nil
}

// GetTRC20Balance 查詢某地址的 USDT (TRC-20) 餘額，回傳以 USDT 為單位的浮點數
func (c *Client) GetTRC20Balance(address string) (float64, error) {
	url := fmt.Sprintf("%s/v1/accounts/%s", c.BaseURL, address)
	body, err := c.doGet(url)
	if err != nil {
		return 0, err
	}

	var resp struct {
		Data []struct {
			TRC20 []map[string]string `json:"trc20"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, err
	}

	if len(resp.Data) == 0 {
		return 0, nil // 帳戶不存在 = 餘額為 0
	}

	for _, tokenMap := range resp.Data[0].TRC20 {
		if bal, ok := tokenMap[USDTContract]; ok {
			b := new(big.Int)
			b.SetString(bal, 10)
			// USDT 精度 6 位
			f := new(big.Float).SetInt(b)
			divisor := new(big.Float).SetInt64(1_000_000)
			result, _ := new(big.Float).Quo(f, divisor).Float64()
			return result, nil
		}
	}
	return 0, nil
}

// GetTRXBalance 查詢某地址的 TRX 餘額（以 TRX 為單位）
func (c *Client) GetTRXBalance(address string) (float64, error) {
	url := fmt.Sprintf("%s/v1/accounts/%s", c.BaseURL, address)
	body, err := c.doGet(url)
	if err != nil {
		return 0, err
	}

	var resp struct {
		Data []struct {
			Balance int64 `json:"balance"` // Sun 為單位
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, err
	}
	if len(resp.Data) == 0 {
		return 0, nil
	}
	return float64(resp.Data[0].Balance) / 1_000_000, nil
}

// CreateTRXTransfer 構建一筆 TRX 轉帳交易（透過 TronGrid Full Node API）
func (c *Client) CreateTRXTransfer(fromAddr, toAddr string, amountSun int64) (map[string]interface{}, error) {
	payload := map[string]interface{}{
		"owner_address": fromAddr,
		"to_address":    toAddr,
		"amount":        amountSun,
		"visible":       true,
	}
	return c.doPost(c.BaseURL+"/wallet/createtransaction", payload)
}

// CreateTRC20Transfer 構建一筆 TRC-20 (USDT) 轉帳交易
// amount 以最小單位（6 位精度）計算，例如 1 USDT = 1000000
func (c *Client) CreateTRC20Transfer(fromAddr, toAddr string, amountRaw *big.Int) (map[string]interface{}, error) {
	// TRC-20 Transfer: function transfer(address,uint256)
	// Selector: a9059cbb
	toHex, err := tronAddressToHex(toAddr)
	if err != nil {
		return nil, fmt.Errorf("地址轉換失敗: %w", err)
	}
	// 去掉 0x41 前綴，padding to 32 bytes
	if len(toHex) >= 2 {
		toHex = toHex[2:] // 去掉 41 前綴
	}
	paddedTo := fmt.Sprintf("%064s", toHex)
	paddedAmount := fmt.Sprintf("%064s", amountRaw.Text(16))

	parameter := paddedTo + paddedAmount

	payload := map[string]interface{}{
		"owner_address":     fromAddr,
		"contract_address":  USDTContract,
		"function_selector": "transfer(address,uint256)",
		"parameter":         parameter,
		"fee_limit":         50_000_000, // 50 TRX max fee
		"call_value":        0,
		"visible":           true,
	}
	return c.doPost(c.BaseURL+"/wallet/triggersmartcontract", payload)
}

// SignTransaction 用私鑰簽署交易
func SignTransaction(txRaw map[string]interface{}, privKeyHex string) (map[string]interface{}, error) {
	privBytes, err := hex.DecodeString(privKeyHex)
	if err != nil {
		return nil, err
	}
	privateKey, err := crypto.ToECDSA(privBytes)
	if err != nil {
		return nil, err
	}

	// 取得 txID (交易雜湊)
	txID, ok := txRaw["txID"].(string)
	if !ok {
		return nil, fmt.Errorf("交易缺少 txID 欄位")
	}

	txIDBytes, err := hex.DecodeString(txID)
	if err != nil {
		return nil, err
	}

	sig, err := crypto.Sign(txIDBytes, privateKey)
	if err != nil {
		return nil, fmt.Errorf("簽署失敗: %w", err)
	}

	txRaw["signature"] = []string{hex.EncodeToString(sig)}
	return txRaw, nil
}

// BroadcastTransaction 廣播簽好的交易到 TRON 網路
func (c *Client) BroadcastTransaction(signedTx map[string]interface{}) (string, error) {
	result, err := c.doPost(c.BaseURL+"/wallet/broadcasttransaction", signedTx)
	if err != nil {
		return "", err
	}

	if success, ok := result["result"].(bool); ok && success {
		txid, _ := result["txid"].(string)
		return txid, nil
	}

	msg, _ := result["message"].(string)
	if msg == "" {
		msgBytes, _ := json.Marshal(result)
		msg = string(msgBytes)
	}
	return "", fmt.Errorf("廣播失敗: %s", msg)
}

// --- 內部工具函數 ---

func (c *Client) doGet(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if c.APIKey != "" {
		req.Header.Add("TRON-PRO-API-KEY", c.APIKey)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("TronGrid API HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) doPost(url string, payload interface{}) (map[string]interface{}, error) {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Add("TRON-PRO-API-KEY", c.APIKey)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// tronAddressToHex 將 TRON Base58 地址轉為 Hex（含 0x41 前綴）
func tronAddressToHex(addr string) (string, error) {
	decoded := decodeBase58(addr)
	if len(decoded) < 25 {
		return "", fmt.Errorf("地址長度不正確")
	}
	// 去掉 checksum（最後 4 bytes）
	payload := decoded[:len(decoded)-4]

	// 驗證 checksum
	h1 := sha256.Sum256(payload)
	h2 := sha256.Sum256(h1[:])
	if !bytes.Equal(h2[:4], decoded[len(decoded)-4:]) {
		return "", fmt.Errorf("地址 checksum 驗證失敗")
	}

	return hex.EncodeToString(payload), nil
}

// decodeBase58 Base58 解碼
func decodeBase58(s string) []byte {
	result := big.NewInt(0)
	base := big.NewInt(58)

	for _, c := range s {
		idx := -1
		for i, a := range base58Alphabet {
			if a == c {
				idx = i
				break
			}
		}
		if idx == -1 {
			return nil
		}
		result.Mul(result, base)
		result.Add(result, big.NewInt(int64(idx)))
	}

	// 加回前導零
	numLeadingZeros := 0
	for _, c := range s {
		if c != rune(base58Alphabet[0]) {
			break
		}
		numLeadingZeros++
	}

	resultBytes := result.Bytes()
	return append(make([]byte, numLeadingZeros), resultBytes...)
}

var base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
