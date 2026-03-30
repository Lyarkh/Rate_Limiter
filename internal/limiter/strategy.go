package limiter

import "context"

// Strategy define a interface de persistencia para o rate limiter.
// Permite trocar o mecanismo de storage (Redis, memoria, etc.) sem alterar a logica de negocio.
type Strategy interface {
	// Allow verifica se a key (IP ou Token) pode fazer uma requisicao.
	// Retorna true se permitido, false se bloqueado.
	// limit: maximo de requisicoes por segundo.
	// blockDuration: tempo de bloqueio em segundos apos exceder o limite.
	Allow(ctx context.Context, key string, limit int, blockDuration int) (bool, error)
}
