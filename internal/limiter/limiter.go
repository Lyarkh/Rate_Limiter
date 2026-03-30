package limiter

import "context"

type Limiter struct {
	strategy       Strategy
	limitIP        int
	limitToken     int
	blockDuration  int
}

func NewLimiter(strategy Strategy, limitIP, limitToken, blockDuration int) *Limiter {
	return &Limiter{
		strategy:      strategy,
		limitIP:       limitIP,
		limitToken:    limitToken,
		blockDuration: blockDuration,
	}
}

// Allow verifica se a requisicao e permitida.
// Se token != "", usa limite de token (precedencia Token > IP).
// Caso contrario, usa limite de IP.
func (l *Limiter) Allow(ctx context.Context, ip, token string) (bool, error) {
	if token != "" {
		key := "token:" + token
		return l.strategy.Allow(ctx, key, l.limitToken, l.blockDuration)
	}

	key := "ip:" + ip
	return l.strategy.Allow(ctx, key, l.limitIP, l.blockDuration)
}
