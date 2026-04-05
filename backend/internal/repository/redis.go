package repository

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"isp-billing/internal/domain"
)

type RedisCache struct {
	Client *redis.Client
}

func NewRedisCache(addr string) *RedisCache {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		DB:           0,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     20,
	})

	if _, err := client.Ping(context.Background()).Result(); err != nil {
		log.Printf("WARNING: Redis not reachable at %s: %v", addr, err)
	} else {
		log.Printf("Redis connected at %s", addr)
	}
	return &RedisCache{Client: client}
}

// ─── Stats Cache ──────────────────────────────────────────────────────────────

func (r *RedisCache) SetSystemStats(stats *domain.SystemStats) error {
	data, err := json.Marshal(stats)
	if err != nil {
		return err
	}
	return r.Client.Set(context.Background(), "system:stats", data, 10*time.Second).Err()
}

func (r *RedisCache) GetSystemStats() (*domain.SystemStats, error) {
	data, err := r.Client.Get(context.Background(), "system:stats").Bytes()
	if err != nil {
		return nil, err
	}
	var stats domain.SystemStats
	return &stats, json.Unmarshal(data, &stats)
}

// ─── Session Cache (fast lookup) ──────────────────────────────────────────────

func (r *RedisCache) SetSessionCache(session *domain.Session) error {
	data, _ := json.Marshal(session)
	key := "session:" + session.Username
	return r.Client.Set(context.Background(), key, data, 30*time.Minute).Err()
}

func (r *RedisCache) GetSessionCache(username string) (*domain.Session, error) {
	data, err := r.Client.Get(context.Background(), "session:"+username).Bytes()
	if err != nil {
		return nil, err
	}
	var s domain.Session
	return &s, json.Unmarshal(data, &s)
}

func (r *RedisCache) DeleteSessionCache(username string) error {
	return r.Client.Del(context.Background(), "session:"+username).Err()
}

// ─── Rate Tracking ────────────────────────────────────────────────────────────

func (r *RedisCache) IncrSessionBytes(username string, rx, tx int64) error {
	pipe := r.Client.Pipeline()
	pipe.IncrBy(context.Background(), "bytes:rx:"+username, rx)
	pipe.IncrBy(context.Background(), "bytes:tx:"+username, tx)
	pipe.Expire(context.Background(), "bytes:rx:"+username, 2*time.Minute)
	pipe.Expire(context.Background(), "bytes:tx:"+username, 2*time.Minute)
	_, err := pipe.Exec(context.Background())
	return err
}
