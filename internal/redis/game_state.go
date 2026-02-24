package redis

import (
	"fmt"
	"strconv"

	"mahjong/pkg/cache"

	"github.com/go-redis/redis/v8"
)

// InitMatch 在 Redis 中快取對局的初始餘額
func InitMatch(client *redis.Client, matchID string, playerBalances map[string]float64) error {
	pipe := client.TxPipeline()
	for p, bal := range playerBalances {
		key := fmt.Sprintf("match:%s:player:%s:balance", matchID, p)
		pipe.Set(cache.Ctx, key, bal, 0)
	}

	rakeKey := fmt.Sprintf("match:%s:rake", matchID)
	pipe.Set(cache.Ctx, rakeKey, 0.0, 0)

	_, err := pipe.Exec(cache.Ctx)
	return err
}

// ActionResult 遊戲動作的結果
type ActionResult struct {
	Success      bool
	BankruptUser string
	NewBalances  map[string]float64
}

// ProcessGameAction 使用 Lua 腳本原子性地執行扣款、入帳及抽水
func ProcessGameAction(client *redis.Client, matchID, attackerID, targetID string, amount float64, referrerID string, feeRate float64) (*ActionResult, error) {
	script := `
		local attackerKey = KEYS[1]
		local targetKey = KEYS[2]
		local rakeKey = KEYS[3]
		local referrerKey = KEYS[4]
		
		local actAmount = tonumber(ARGV[1])
		local hasReferrer = ARGV[2]
		local feeRate = tonumber(ARGV[3])

		local attackerBal = tonumber(redis.call("GET", attackerKey) or "0")
		
		if attackerBal < actAmount then
			return {0}
		end

		local platformFee = actAmount * feeRate
		local refFee = 0.0
		local finalPlatformRake = platformFee
		
		if hasReferrer == "true" then
			refFee = platformFee * 0.10
			finalPlatformRake = platformFee - refFee
		end

		local targetReceives = actAmount - platformFee

		redis.call("DECRBYFLOAT", attackerKey, actAmount)
		redis.call("INCRBYFLOAT", targetKey, targetReceives)
		redis.call("INCRBYFLOAT", rakeKey, finalPlatformRake)
		
		if hasReferrer == "true" then
			redis.call("INCRBYFLOAT", referrerKey, refFee)
		end
		
		local newAttackerBal = tonumber(redis.call("GET", attackerKey))
		local newTargetBal = tonumber(redis.call("GET", targetKey))
		
		return {1, newAttackerBal, newTargetBal}
	`

	attackerKey := fmt.Sprintf("match:%s:player:%s:balance", matchID, attackerID)
	targetKey := fmt.Sprintf("match:%s:player:%s:balance", matchID, targetID)
	rakeKey := fmt.Sprintf("match:%s:rake", matchID)

	refKey := ""
	hasRefFlag := "false"
	if referrerID != "" && referrerID != "0" {
		refKey = fmt.Sprintf("user:%s:referral_balance", referrerID)
		hasRefFlag = "true"
	}

	keys := []string{attackerKey, targetKey, rakeKey, refKey}
	args := []interface{}{fmt.Sprintf("%f", amount), hasRefFlag, fmt.Sprintf("%f", feeRate)}

	res, err := client.Eval(cache.Ctx, script, keys, args...).Slice()
	if err != nil {
		return nil, err
	}

	status := res[0].(int64)
	if status == 0 {
		return &ActionResult{Success: false, BankruptUser: attackerID}, nil
	}

	attackerBalStr := res[1].(string)
	targetBalStr := res[2].(string)

	aBal, _ := strconv.ParseFloat(attackerBalStr, 64)
	tBal, _ := strconv.ParseFloat(targetBalStr, 64)

	return &ActionResult{
		Success: true,
		NewBalances: map[string]float64{
			attackerID: aBal,
			targetID:   tBal,
		},
	}, nil
}

// FinalSettle 讀取最終結算並清除 Redis 暫存鍵
func FinalSettle(client *redis.Client, matchID string, players []string) (map[string]float64, float64, error) {
	pipe := client.TxPipeline()

	cmds := make(map[string]*redis.StringCmd)
	for _, p := range players {
		key := fmt.Sprintf("match:%s:player:%s:balance", matchID, p)
		cmds[p] = pipe.Get(cache.Ctx, key)
	}

	rakeKey := fmt.Sprintf("match:%s:rake", matchID)
	rakeCmd := pipe.Get(cache.Ctx, rakeKey)

	_, err := pipe.Exec(cache.Ctx)
	if err != nil && err != redis.Nil {
		return nil, 0, err
	}

	balances := make(map[string]float64)
	for p, cmd := range cmds {
		val, _ := strconv.ParseFloat(cmd.Val(), 64)
		balances[p] = val
	}

	rakeVal, _ := strconv.ParseFloat(rakeCmd.Val(), 64)

	// 清除暫存鍵
	delPipe := client.TxPipeline()
	for _, p := range players {
		key := fmt.Sprintf("match:%s:player:%s:balance", matchID, p)
		delPipe.Del(cache.Ctx, key)
	}
	delPipe.Del(cache.Ctx, rakeKey)
	delPipe.Exec(cache.Ctx)

	return balances, rakeVal, nil
}
