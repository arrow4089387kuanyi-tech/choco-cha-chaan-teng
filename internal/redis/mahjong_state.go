package redis

import (
	"fmt"
	"strconv"

	"mahjong/pkg/cache"

	"github.com/go-redis/redis/v8"
)

// ProcessWinAction 使用 Lua 腳本原子性地處理胡牌結算
// 計算公式：贏家總獎金 = 番數 × 底注 × 3（三家賠付）
// 平台依動態比率抽水，推薦人獲得抽水的 10%
func ProcessWinAction(client *redis.Client, matchID, winnerID string, losers []string, fan int, baseBet float64, referrerID string, feeRate float64) (*ActionResult, error) {
	script := `
		local winnerKey = KEYS[1]
		local loser1Key = KEYS[2]
		local loser2Key = KEYS[3]
		local loser3Key = KEYS[4]
		local rakeKey   = KEYS[5]
		local refKey    = KEYS[6]
		
		local fanMult = tonumber(ARGV[1])
		local baseBet = tonumber(ARGV[2])
		local hasReferrer = ARGV[3]
		local feeRate = tonumber(ARGV[4])
		
		local penaltyPerLoser = fanMult * baseBet
		local totalPot = penaltyPerLoser * 3
		
		local l1Bal = tonumber(redis.call("GET", loser1Key) or "0")
		local l2Bal = tonumber(redis.call("GET", loser2Key) or "0")
		local l3Bal = tonumber(redis.call("GET", loser3Key) or "0")
		
		local bankruptUser = ""
		if l1Bal < penaltyPerLoser then bankruptUser = KEYS[2] end
		if l2Bal < penaltyPerLoser then bankruptUser = KEYS[3] end
		if l3Bal < penaltyPerLoser then bankruptUser = KEYS[4] end
		
		if bankruptUser ~= "" then
			return {0, bankruptUser}
		end

		redis.call("DECRBYFLOAT", loser1Key, penaltyPerLoser)
		redis.call("DECRBYFLOAT", loser2Key, penaltyPerLoser)
		redis.call("DECRBYFLOAT", loser3Key, penaltyPerLoser)
		
		local platformFee = totalPot * feeRate
		local refFee = 0.0
		local finalPlatformRake = platformFee
		
		if hasReferrer == "true" then
			refFee = platformFee * 0.10
			finalPlatformRake = platformFee - refFee
		end

		local winnerReceives = totalPot - platformFee

		redis.call("INCRBYFLOAT", winnerKey, winnerReceives)
		redis.call("INCRBYFLOAT", rakeKey, finalPlatformRake)
		
		if hasReferrer == "true" then
			redis.call("INCRBYFLOAT", refKey, refFee)
		end
		
		return {1, 
			redis.call("GET", winnerKey),
			redis.call("GET", loser1Key),
			redis.call("GET", loser2Key),
			redis.call("GET", loser3Key)
		}
	`

	winnerKey := fmt.Sprintf("match:%s:player:%s:balance", matchID, winnerID)
	loser1Key := fmt.Sprintf("match:%s:player:%s:balance", matchID, losers[0])
	loser2Key := fmt.Sprintf("match:%s:player:%s:balance", matchID, losers[1])
	loser3Key := fmt.Sprintf("match:%s:player:%s:balance", matchID, losers[2])
	rakeKey := fmt.Sprintf("match:%s:rake", matchID)

	refKey := ""
	hasRefFlag := "false"
	if referrerID != "" && referrerID != "0" {
		refKey = fmt.Sprintf("user:%s:referral_balance", referrerID)
		hasRefFlag = "true"
	}

	keys := []string{winnerKey, loser1Key, loser2Key, loser3Key, rakeKey, refKey}
	args := []interface{}{fan, baseBet, hasRefFlag, fmt.Sprintf("%f", feeRate)}

	res, err := client.Eval(cache.Ctx, script, keys, args...).Slice()
	if err != nil {
		return nil, err
	}

	status := res[0].(int64)
	if status == 0 {
		return &ActionResult{Success: false, BankruptUser: res[1].(string)}, nil
	}

	balances := make(map[string]float64)
	wb, _ := strconv.ParseFloat(res[1].(string), 64)
	l1b, _ := strconv.ParseFloat(res[2].(string), 64)
	l2b, _ := strconv.ParseFloat(res[3].(string), 64)
	l3b, _ := strconv.ParseFloat(res[4].(string), 64)

	balances[winnerID] = wb
	balances[losers[0]] = l1b
	balances[losers[1]] = l2b
	balances[losers[2]] = l3b

	return &ActionResult{
		Success:     true,
		NewBalances: balances,
	}, nil
}
