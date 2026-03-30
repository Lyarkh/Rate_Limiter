package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Lyarkh/Rate_Limiter/internal/handler"
	"github.com/Lyarkh/Rate_Limiter/internal/limiter"
	"github.com/Lyarkh/Rate_Limiter/internal/middleware"
	"github.com/redis/go-redis/v9"

	"os"
)

const blockedMessage = "you have reached the maximum number of requests or actions allowed within a certain time frame"

func setupRedis(t *testing.T) *redis.Client {
	t.Helper()

	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr: host + ":" + port,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("nao foi possivel conectar ao Redis: %v", err)
	}

	// Limpa o Redis antes de cada teste
	rdb.FlushAll(ctx)
	return rdb
}

func setupServer(rdb *redis.Client, limitIP, limitToken, blockDuration int) *httptest.Server {
	strategy := limiter.NewRedisStrategy(rdb)
	lmt := limiter.NewLimiter(strategy, limitIP, limitToken, blockDuration)

	mux := http.NewServeMux()
	mux.HandleFunc("/", handler.Hello)

	wrapped := middleware.RateLimiter(lmt)(mux)
	return httptest.NewServer(wrapped)
}

func doRequest(url string, apiKey string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("API_KEY", apiKey)
	}
	return http.DefaultClient.Do(req)
}

func TestRateLimitByIP_ExceedLimit(t *testing.T) {
	rdb := setupRedis(t)
	defer rdb.Close()

	limitIP := 5
	srv := setupServer(rdb, limitIP, 100, 5)
	defer srv.Close()

	// Envia requisicoes ate o limite
	for i := 0; i < limitIP; i++ {
		resp, err := doRequest(srv.URL+"/", "")
		if err != nil {
			t.Fatalf("requisicao %d falhou: %v", i+1, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("requisicao %d: esperava 200, recebeu %d", i+1, resp.StatusCode)
		}
		resp.Body.Close()
	}

	// Proxima requisicao deve ser bloqueada
	resp, err := doRequest(srv.URL+"/", "")
	if err != nil {
		t.Fatalf("requisicao bloqueada falhou: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("esperava 429, recebeu %d", resp.StatusCode)
	}
}

func TestRateLimitByToken_ExceedLimit(t *testing.T) {
	rdb := setupRedis(t)
	defer rdb.Close()

	limitToken := 5
	srv := setupServer(rdb, 100, limitToken, 5)
	defer srv.Close()

	token := "test-token-001"

	for i := 0; i < limitToken; i++ {
		resp, err := doRequest(srv.URL+"/", token)
		if err != nil {
			t.Fatalf("requisicao %d falhou: %v", i+1, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("requisicao %d: esperava 200, recebeu %d", i+1, resp.StatusCode)
		}
		resp.Body.Close()
	}

	resp, err := doRequest(srv.URL+"/", token)
	if err != nil {
		t.Fatalf("requisicao bloqueada falhou: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("esperava 429, recebeu %d", resp.StatusCode)
	}
}

func TestPrecedence_TokenOverIP(t *testing.T) {
	rdb := setupRedis(t)
	defer rdb.Close()

	// IP limit baixo (3), Token limit alto (10)
	limitIP := 3
	limitToken := 10
	srv := setupServer(rdb, limitIP, limitToken, 5)
	defer srv.Close()

	token := "high-limit-token"

	// Envia mais requisicoes do que o limite de IP permite
	// Mas usando token, deve usar o limite do token (10)
	for i := 0; i < limitIP+2; i++ {
		resp, err := doRequest(srv.URL+"/", token)
		if err != nil {
			t.Fatalf("requisicao %d falhou: %v", i+1, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("requisicao %d: esperava 200 (token limit %d), recebeu %d", i+1, limitToken, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestBlockDuration_RejectsWhileBlocked(t *testing.T) {
	rdb := setupRedis(t)
	defer rdb.Close()

	limitIP := 2
	blockDuration := 3 // 3 segundos
	srv := setupServer(rdb, limitIP, 100, blockDuration)
	defer srv.Close()

	// Excede o limite
	for i := 0; i < limitIP+1; i++ {
		resp, _ := doRequest(srv.URL+"/", "")
		resp.Body.Close()
	}

	// Durante o bloqueio, todas as requisicoes devem retornar 429
	time.Sleep(500 * time.Millisecond)
	resp, err := doRequest(srv.URL+"/", "")
	if err != nil {
		t.Fatalf("requisicao durante bloqueio falhou: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("esperava 429 durante bloqueio, recebeu %d", resp.StatusCode)
	}
}

func TestBlockDuration_ReleasesAfterExpiry(t *testing.T) {
	rdb := setupRedis(t)
	defer rdb.Close()

	limitIP := 2
	blockDuration := 2 // 2 segundos de bloqueio
	srv := setupServer(rdb, limitIP, 100, blockDuration)
	defer srv.Close()

	// Excede o limite
	for i := 0; i < limitIP+1; i++ {
		resp, _ := doRequest(srv.URL+"/", "")
		resp.Body.Close()
	}

	// Espera o bloqueio expirar
	time.Sleep(time.Duration(blockDuration)*time.Second + 500*time.Millisecond)

	// Apos o bloqueio, deve voltar a aceitar
	resp, err := doRequest(srv.URL+"/", "")
	if err != nil {
		t.Fatalf("requisicao apos bloqueio falhou: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("esperava 200 apos bloqueio expirar, recebeu %d", resp.StatusCode)
	}
}
