package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

// CacheManager handles caching logic with cache-aside pattern
type CacheManager struct {
	redis *redis.Client
	ttl   time.Duration
}

// NewCacheManager creates a new cache manager
func NewCacheManager(redisAddr string, ttl time.Duration) (*CacheManager, error) {
	client := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})

	// Test connection
	if _, err := client.Ping(context.Background()).Result(); err != nil {
		return nil, err
	}

	return &CacheManager{
		redis: client,
		ttl:   ttl,
	}, nil
}

// Get retrieves a value from cache
func (cm *CacheManager) Get(ctx context.Context, key string, result interface{}) error {
	val, err := cm.redis.Get(ctx, key).Result()
	if err == redis.Nil {
		return ErrCacheMiss
	}
	if err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(val), result); err != nil {
		return err
	}

	return nil
}

// Set stores a value in cache
func (cm *CacheManager) Set(ctx context.Context, key string, value interface{}, ttl time.Duration) error {
	if ttl == 0 {
		ttl = cm.ttl
	}

	data, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return cm.redis.Set(ctx, key, data, ttl).Err()
}

// Delete removes a value from cache
func (cm *CacheManager) Delete(ctx context.Context, key string) error {
	return cm.redis.Del(ctx, key).Err()
}

// Invalidate removes multiple values from cache (pattern-based)
func (cm *CacheManager) Invalidate(ctx context.Context, pattern string) error {
	iter := cm.redis.Scan(ctx, 0, pattern, 0).Iterator()
	var keys []string

	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}

	if len(keys) > 0 {
		return cm.redis.Del(ctx, keys...).Err()
	}

	return nil
}

// Close closes the Redis connection
func (cm *CacheManager) Close() error {
	return cm.redis.Close()
}
