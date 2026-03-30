package limiter

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisStrategy struct {
	client *redis.Client
}

func NewRedisStrategy(client *redis.Client) *RedisStrategy {
	return &RedisStrategy{client: client}
}

func (r *RedisStrategy) Allow(ctx context.Context, key string, limit int, blockDuration int) (bool, error) {
	blockedKey := "blocked:" + key

	// Verifica se a key esta bloqueada
	blocked, err := r.client.Exists(ctx, blockedKey).Result()
	if err != nil {
		return false, err
	}
	if blocked > 0 {
		return false, nil
	}

	counterKey := "counter:" + key

	// Incrementa o contador
	count, err := r.client.Incr(ctx, counterKey).Result()
	if err != nil {
		return false, err
	}

	// Se for a primeira requisicao na janela, define TTL de 1 segundo
	if count == 1 {
		r.client.Expire(ctx, counterKey, time.Second)
	}

	// Se excedeu o limite, bloqueia a key
	if int(count) > limit {
		r.client.Set(ctx, blockedKey, 1, time.Duration(blockDuration)*time.Second)
		r.client.Del(ctx, counterKey)
		return false, nil
	}

	return true, nil
}
