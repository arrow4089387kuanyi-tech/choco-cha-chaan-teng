package game

import (
	"fmt"
	"sync"

	"github.com/google/uuid"
)

// PrivateRoomManager 管理四人私房
type PrivateRoomManager struct {
	rooms map[string][]string // RoomID -> []PlayerID (Client.UserID)
	mu    sync.RWMutex
}

// GlobalRoomManager 全域私房管理器
var GlobalRoomManager = &PrivateRoomManager{
	rooms: make(map[string][]string),
}

// CreateRoom 建立一個新房間並回傳隨機 8 碼房間號
func (rm *PrivateRoomManager) CreateRoom(creatorID string) string {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	roomCode := uuid.New().String()[:8]
	roomID := "room_" + roomCode
	rm.rooms[roomID] = []string{creatorID}
	return roomID
}

// JoinRoom 玩家加入指定的私房
// 滿 4 人時會一併回傳玩家陣列並從快取中移除該房間以利啟動對局
func (rm *PrivateRoomManager) JoinRoom(roomID, playerID string) ([]string, error) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	players, exists := rm.rooms[roomID]
	if !exists {
		return nil, fmt.Errorf("房間不存在或已過期")
	}

	// 檢查是否已在房間內
	for _, p := range players {
		if p == playerID {
			return players, nil
		}
	}

	if len(players) >= 4 {
		return nil, fmt.Errorf("房間已滿")
	}

	players = append(players, playerID)
	rm.rooms[roomID] = players

	if len(players) == 4 {
		// 滿員，清理房間並準備發車
		delete(rm.rooms, roomID)
		return players, nil
	}

	return players, nil
}
