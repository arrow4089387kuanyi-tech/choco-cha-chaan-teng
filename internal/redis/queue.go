package redis

import (
	"encoding/json"
	"fmt"
	"log"

	"mahjong/pkg/cache"

	"github.com/go-redis/redis/v8"
)

// QueueTicket 貪婪配對的排隊票券
type QueueTicket struct {
	Players []string `json:"players"`
	Type    string   `json:"type"` // "solo" 或 "duo"
}

// GetQueueKey 回傳指定遊戲模式的 Redis 排隊鍵名
func GetQueueKey(gameMode string) string {
	if gameMode == "" {
		gameMode = "hk"
	}
	return "mahjong:match_queue:" + gameMode
}

// JoinQueue 將使用者或隊伍加入指定遊戲模式的配對排隊
func JoinQueue(players []string, gameMode string) error {
	client := cache.GetRedis()
	queueKey := GetQueueKey(gameMode)

	ticketType := "solo"
	if len(players) > 1 {
		ticketType = "duo"
	}

	ticket := QueueTicket{
		Players: players,
		Type:    ticketType,
	}

	data, err := json.Marshal(ticket)
	if err != nil {
		return err
	}

	err = client.RPush(cache.Ctx, queueKey, string(data)).Err()
	if err != nil {
		return fmt.Errorf("加入配對排隊失敗: %w", err)
	}
	return nil
}

// CheckAndPopMatchQueue 執行貪婪填充演算法（Greedy Fill），遇到空位不足的雙排時跳過，繼續找單排
func CheckAndPopMatchQueue(client *redis.Client, gameMode string) ([]string, error) {
	queueKey := GetQueueKey(gameMode)

	script := `
		local queueKey = KEYS[1]
		local qlen = redis.call("LLEN", queueKey)
		local needed = 4
		local selected = {}
		
		if qlen == 0 then return {} end
		
		local allItems = redis.call("LRANGE", queueKey, 0, -1)
		local keep = {}
		
		for i, itemStr in ipairs(allItems) do
			if needed == 0 then
				table.insert(keep, itemStr)
			else
				local item = cjson.decode(itemStr)
				local pCount = #item.players
				if pCount <= needed then
					needed = needed - pCount
					for j, p in ipairs(item.players) do
						table.insert(selected, p)
					end
				else
					-- 貪婪跳過：位置不夠容納此雙排，保留之，繼續往後找單排
					table.insert(keep, itemStr)
				end
			end
		end
		
		if needed == 0 then
			redis.call("DEL", queueKey)
			if #keep > 0 then
				for i=1, #keep do
					redis.call("RPUSH", queueKey, keep[i])
				end
			end
			return selected
		else
			return {}
		end
	`

	res, err := client.Eval(cache.Ctx, script, []string{queueKey}).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, err
	}

	playerOpts, ok := res.([]interface{})
	if !ok || len(playerOpts) == 0 {
		return nil, nil
	}

	var players []string
	for _, p := range playerOpts {
		if str, ok := p.(string); ok {
			players = append(players, str)
		}
	}

	if len(players) == 4 {
		log.Printf("[貪婪配對] 成功湊滿 4 人: %v", players)
		return players, nil
	}

	return nil, nil
}
