package services

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"

	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/crypto/sha3"
)

var base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// GenerateTronKeypair 生成一組全新的隨機 TRON 錢包（secp256k1）
// 回傳 (Base58 地址, 私鑰 HEX, error)
func GenerateTronKeypair() (string, string, error) {
	privateKey, err := crypto.GenerateKey()
	if err != nil {
		return "", "", fmt.Errorf("生成 secp256k1 私鑰失敗: %w", err)
	}

	privKeyHex := hex.EncodeToString(crypto.FromECDSA(privateKey))
	address := pubKeyToTronAddress(&privateKey.PublicKey)

	return address, privKeyHex, nil
}

// DeriveKeypairFromSeed 從主種子 + 用戶序號，確定性派生出一組金鑰對。
// 同一組 (seed, index) 永遠產出相同的地址與私鑰。
func DeriveKeypairFromSeed(index uint) (address string, privKeyHex string, err error) {
	seedHex := os.Getenv("TRON_MASTER_SEED")
	if seedHex == "" {
		return "", "", fmt.Errorf("環境變數 TRON_MASTER_SEED 未設定")
	}

	seed, err := hex.DecodeString(seedHex)
	if err != nil {
		return "", "", fmt.Errorf("TRON_MASTER_SEED 格式錯誤（需 hex 字串）: %w", err)
	}

	// 確定性派生：SHA256(seed || "tron-deposit" || index_big_endian)
	h := sha256.New()
	h.Write(seed)
	h.Write([]byte("tron-deposit"))
	indexBytes := big.NewInt(int64(index)).Bytes()
	// 固定 4 bytes (big-endian)
	padded := make([]byte, 4)
	copy(padded[4-len(indexBytes):], indexBytes)
	h.Write(padded)
	derivedKey := h.Sum(nil) // 32 bytes

	privateKey, err := crypto.ToECDSA(derivedKey)
	if err != nil {
		return "", "", fmt.Errorf("派生私鑰失敗 (index=%d): %w", index, err)
	}

	privKeyHex = hex.EncodeToString(crypto.FromECDSA(privateKey))
	address = pubKeyToTronAddress(&privateKey.PublicKey)

	return address, privKeyHex, nil
}

// PrivKeyHexToAddress 從私鑰 hex 字串還原 TRON 地址
func PrivKeyHexToAddress(privKeyHex string) (string, error) {
	privKeyBytes, err := hex.DecodeString(privKeyHex)
	if err != nil {
		return "", err
	}
	privateKey, err := crypto.ToECDSA(privKeyBytes)
	if err != nil {
		return "", err
	}
	return pubKeyToTronAddress(&privateKey.PublicKey), nil
}

// pubKeyToTronAddress 將 ECDSA 公鑰轉換為 TRON Base58Check 地址
func pubKeyToTronAddress(pubKey *ecdsa.PublicKey) string {
	// 取未壓縮公鑰（去掉 0x04 前綴）
	pubBytes := crypto.FromECDSAPub(pubKey)
	if len(pubBytes) > 0 && pubBytes[0] == 4 {
		pubBytes = pubBytes[1:]
	}

	// Keccak256 雜湊
	hash := sha3.NewLegacyKeccak256()
	hash.Write(pubBytes)
	keccak := hash.Sum(nil)

	// TRON 地址 = 0x41 + Keccak256 後 20 bytes
	addressBytes := append([]byte{0x41}, keccak[12:]...)

	// 雙 SHA256 Checksum
	h1 := sha256.Sum256(addressBytes)
	h2 := sha256.Sum256(h1[:])
	checksum := h2[:4]

	// Base58Check 編碼
	return encodeBase58(append(addressBytes, checksum...))
}

// encodeBase58 TRON 標準 Base58 編碼
func encodeBase58(b []byte) string {
	x := new(big.Int).SetBytes(b)
	answer := make([]byte, 0, len(b)*2)
	mod := new(big.Int)
	zero := big.NewInt(0)
	base := big.NewInt(58)

	for x.Cmp(zero) > 0 {
		x.DivMod(x, base, mod)
		answer = append(answer, base58Alphabet[mod.Int64()])
	}

	for _, i := range b {
		if i != 0 {
			break
		}
		answer = append(answer, base58Alphabet[0])
	}

	for i, j := 0, len(answer)-1; i < j; i, j = i+1, j-1 {
		answer[i], answer[j] = answer[j], answer[i]
	}

	return string(answer)
}
