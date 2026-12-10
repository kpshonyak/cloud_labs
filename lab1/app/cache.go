package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type cache struct {
	rdb *redis.Client
	ttl time.Duration
}

func newCache() *cache {
	addr := os.Getenv("REDIS_ADDR")
	enabled, _ := strconv.ParseBool(os.Getenv("CACHE_ENABLED"))
	if addr == "" || !enabled {
		log.Printf("cache: disabled")
		return &cache{}
	}

	ttl := 30 * time.Second
	if s, err := strconv.Atoi(os.Getenv("CACHE_TTL_SECONDS")); err == nil && s > 0 {
		ttl = time.Duration(s) * time.Second
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
	})
	log.Printf("cache: enabled, redis=%s ttl=%s", addr, ttl)
	return &cache{rdb: rdb, ttl: ttl}
}

func (c *cache) get(ctx context.Context, key string) ([]byte, bool) {
	if c.rdb == nil {
		return nil, false
	}
	b, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Printf("cache get %s: %v", key, err)
		}
		return nil, false
	}
	return b, true
}

func (c *cache) set(ctx context.Context, key string, value []byte) {
	if c.rdb == nil {
		return
	}
	if err := c.rdb.Set(ctx, key, value, c.ttl).Err(); err != nil {
		log.Printf("cache set %s: %v", key, err)
	}
}
