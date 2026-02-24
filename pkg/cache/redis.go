package cache

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

// Ctx 全域 Redis 上下文
var Ctx = context.Background()

var (
	instance *redis.Client
	once     sync.Once
)

// GetRedis 取得 Redis 單例連線（執行緒安全）
func GetRedis() *redis.Client {
	once.Do(func() {
		instance = connectRedis()
	})
	return instance
}

// InitRedis 初始化 Redis 連線（已棄用，請使用 GetRedis）
// 保留此函式以維持向後相容性，內部呼叫 GetRedis
func InitRedis() *redis.Client {
	return GetRedis()
}

// connectRedis 建立 Redis 連線，含重試機制
func connectRedis() *redis.Client {
	host := os.Getenv("REDIS_HOST")
	port := os.Getenv("REDIS_PORT")
	password := os.Getenv("REDIS_PASSWORD")

	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "6379"
	}

	addr := fmt.Sprintf("%s:%s", host, port)

	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       0,
	})

	for i := 0; i < 5; i++ {
		_, err := client.Ping(Ctx).Result()
		if err == nil {
			log.Println("已成功連線至 Redis")
			return client
		}
		log.Printf("連線 Redis 失敗，正在重試… (%d/5)", i+1)
		time.Sleep(2 * time.Second)
	}

	log.Fatalf("重試 5 次後仍無法連線至 Redis")
	return nil
}
