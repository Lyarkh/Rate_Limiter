package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/Lyarkh/Rate_Limiter/internal/config"
	"github.com/Lyarkh/Rate_Limiter/internal/handler"
	"github.com/Lyarkh/Rate_Limiter/internal/limiter"
	"github.com/Lyarkh/Rate_Limiter/internal/middleware"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("erro ao carregar config: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("erro ao conectar no Redis: %v", err)
	}

	strategy := limiter.NewRedisStrategy(rdb)
	lmt := limiter.NewLimiter(strategy, cfg.RateLimitIP, cfg.RateLimitToken, cfg.BlockDurationSeconds)

	mux := http.NewServeMux()
	mux.HandleFunc("/", handler.Hello)

	wrappedHandler := middleware.RateLimiter(lmt)(mux)

	addr := fmt.Sprintf(":%s", cfg.WebServerPort)
	log.Printf("servidor iniciado na porta %s", cfg.WebServerPort)
	log.Fatal(http.ListenAndServe(addr, wrappedHandler))
}
