package game

import (
	"math/rand"
	"time"
)

// TileType 麻將牌的花色類型
type TileType string

const (
	Character TileType = "character" // 萬子
	Bamboo    TileType = "bamboo"    // 索子（條子）
	Dot       TileType = "dot"       // 筒子
	Wind      TileType = "wind"      // 風牌（東、南、西、北）
	Dragon    TileType = "dragon"    // 箭牌（中、發、白）
	Flower    TileType = "flower"    // 花牌（春、夏、秋、冬等，選用）
)

// Tile 代表一張麻將牌
type Tile struct {
	ID    int      `json:"id"`
	Type  TileType `json:"type"`
	Value int      `json:"value"` // 數牌 1-9，風牌 1-4，箭牌 1-3
	Name  string   `json:"name"`
}

var randomSource = rand.New(rand.NewSource(time.Now().UnixNano()))

// GenerateDeck 產生標準 136 張麻將牌組（不含花牌）
func GenerateDeck() []Tile {
	var deck []Tile
	id := 1

	// 數牌：萬、索、筒各 1-9，每種 4 張
	suits := []TileType{Character, Bamboo, Dot}
	for _, suit := range suits {
		for i := 1; i <= 9; i++ {
			for j := 0; j < 4; j++ {
				deck = append(deck, Tile{ID: id, Type: suit, Value: i, Name: string(suit)})
				id++
			}
		}
	}

	// 風牌：東(1)、南(2)、西(3)、北(4)，各 4 張
	for i := 1; i <= 4; i++ {
		for j := 0; j < 4; j++ {
			deck = append(deck, Tile{ID: id, Type: Wind, Value: i, Name: "wind"})
			id++
		}
	}

	// 箭牌：中(1)、發(2)、白(3)，各 4 張
	for i := 1; i <= 3; i++ {
		for j := 0; j < 4; j++ {
			deck = append(deck, Tile{ID: id, Type: Dragon, Value: i, Name: "dragon"})
			id++
		}
	}

	return deck
}

// Shuffle 以 Fisher-Yates 演算法洗牌
func Shuffle(deck []Tile) []Tile {
	for i := len(deck) - 1; i > 0; i-- {
		j := randomSource.Intn(i + 1)
		deck[i], deck[j] = deck[j], deck[i]
	}
	return deck
}

// DealTiles 發牌：每位玩家 13 張，莊家（第一位）額外多摸 1 張
func DealTiles(deck []Tile, playerIDs []string) (map[string][]Tile, []Tile) {
	hands := make(map[string][]Tile)

	for i := 0; i < 13; i++ {
		for _, pid := range playerIDs {
			if len(deck) == 0 {
				break
			}
			hands[pid] = append(hands[pid], deck[0])
			deck = deck[1:]
		}
	}

	// 莊家多摸 1 張
	if len(deck) > 0 {
		hands[playerIDs[0]] = append(hands[playerIDs[0]], deck[0])
		deck = deck[1:]
	}

	return hands, deck
}
