# Rate Limiter

## Descricao

Rate Limiter em Go implementado como middleware HTTP. Controla o fluxo de requisicoes por IP ou Token de acesso, com persistencia em Redis e arquitetura baseada no Strategy Pattern.

## Requisitos

- Docker e Docker Compose

## Como configurar

1. Copie o arquivo de exemplo de configuracao:

```bash
cp .env.example .env
```

2. Edite o `.env` conforme necessario (os defaults ja funcionam):

| Variavel | Descricao | Default |
|----------|-----------|---------|
| `REDIS_HOST` | Host do Redis | `redis` |
| `REDIS_PORT` | Porta do Redis | `6379` |
| `RATE_LIMIT_IP` | Max req/s por IP | `10` |
| `RATE_LIMIT_TOKEN` | Max req/s por Token | `100` |
| `BLOCK_DURATION_SECONDS` | Tempo de bloqueio (segundos) | `300` |
| `WEB_SERVER_PORT` | Porta da aplicacao | `8080` |

## Como executar

**IMPORTANTE:** Todos os comandos devem ser executados de dentro da pasta do projeto (`src/Rate_Limiter/`).

```bash
cd src/Rate_Limiter/

# Subir aplicacao + Redis
docker compose up --build -d

# Verificar logs
docker compose logs -f app
```

A aplicacao estara disponivel em `http://localhost:8080`.

## Como testar

### Testes automatizados no container

O projeto inclui um servico `test` dedicado no docker-compose que roda os testes de integracao diretamente no container, conectando ao Redis:

```bash
# Dentro da pasta src/Rate_Limiter/
docker compose --profile test run --rm test
```

Os testes cobrem:
- Eficacia do limite por IP (exceder limite retorna 429)
- Eficacia do limite por Token (exceder limite retorna 429)
- Precedencia Token > IP (token com limite maior nao e bloqueado pelo limite de IP)
- Bloqueio temporal (requisicoes rejeitadas durante periodo de bloqueio)
- Liberacao apos expiracao do bloqueio (volta a aceitar requisicoes)

### Testes manuais — via Docker (recomendado, funciona em qualquer SO)

Chamadas individuais podem usar `docker compose exec` direto:

```bash
# Requisicao simples (usa limite por IP)
docker compose exec app wget -qSO- http://localhost:8080/ 2>&1

# Requisicao com Token (usa limite por Token)
docker compose exec app wget -qSO- --header="API_KEY: meu-token-123" http://localhost:8080/ 2>&1
```

Para testes de rate limit em massa, as requisicoes **devem ser rapidas o suficiente** (dentro da janela de 1 segundo) para demonstrar o bloqueio.
O PowerShell interpola `$i` e `$(...)` mesmo dentro de aspas simples, entao use aspas duplas com escape:

```powershell
# Teste de rate limit por IP — 15 requisicoes rapidas DENTRO do container
# (limite default: 10 req/s — as ultimas serao bloqueadas com 429)
docker compose exec app sh -c "for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do echo Request_num:\`$i; wget -qSO- http://localhost:8080/ 2>&1 | head -1; done"

# Teste de rate limit por Token — 15 requisicoes com token
# (limite default: 100 req/s — todas passam)
docker compose exec app sh -c "for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do echo Request_num:\`$i; wget -qSO- --header='API_KEY: meu-token' http://localhost:8080/ 2>&1 | head -1; done"

# Limpar bloqueios (flush Redis) para testar novamente
docker compose exec redis redis-cli FLUSHALL
```

### Testes manuais — Windows (PowerShell nativo)

No PowerShell, `curl` e um alias para `Invoke-WebRequest`. Use a sintaxe abaixo:

```powershell
# Requisicao simples (usa limite por IP)
Invoke-WebRequest -Uri http://localhost:8080/

# Requisicao com Token (usa limite por Token)
Invoke-WebRequest -Uri http://localhost:8080/ -Headers @{"API_KEY"="meu-token-123"}

# Teste de rate limit por IP — enviar 15 requisicoes rapido
1..15 | ForEach-Object {
  try {
    $r = Invoke-WebRequest -Uri http://localhost:8080/
    Write-Host "Request ${_}: $($r.StatusCode)"
  } catch {
    Write-Host "Request ${_}: $($_.Exception.Response.StatusCode.Value__)"
  }
}

# Teste de rate limit por Token
1..15 | ForEach-Object {
  try {
    $r = Invoke-WebRequest -Uri http://localhost:8080/ -Headers @{"API_KEY"="meu-token-123"}
    Write-Host "Request ${_}: $($r.StatusCode)"
  } catch {
    Write-Host "Request ${_}: $($_.Exception.Response.StatusCode.Value__)"
  }
}
```

### Testes manuais — Linux/macOS (curl nativo)

```bash
# Requisicao simples (usa limite por IP)
curl -v http://localhost:8080/

# Requisicao com Token (usa limite por Token)
curl -v -H "API_KEY: meu-token-123" http://localhost:8080/

# Teste de rate limit por IP — enviar 15 requisicoes rapido
for i in $(seq 1 15); do
  echo "Request $i: $(curl -s -o /dev/null -w '%{http_code}' http://localhost:8080/)"
done

# Teste de rate limit por Token
for i in $(seq 1 15); do
  echo "Request $i: $(curl -s -o /dev/null -w '%{http_code}' -H 'API_KEY: meu-token-123' http://localhost:8080/)"
done
```

## Como parar

```bash
docker compose down
```

## Endpoints

| Metodo | Path | Descricao |
|--------|------|-----------|
| GET | `/` | Retorna `200 OK` se permitido, `429` se bloqueado |

## Arquitetura — Strategy Pattern

A persistencia do rate limiter usa o padrao Strategy, permitindo trocar o mecanismo de storage sem alterar a logica de negocio.

### Interface

```go
type Strategy interface {
    Allow(ctx context.Context, key string, limit int, blockDuration int) (bool, error)
}
```

### Implementacao atual

- **RedisStrategy** (`internal/limiter/redis_strategy.go`): usa Redis para contagem e controle de bloqueio

### Como criar uma nova Strategy

1. Crie um novo arquivo em `internal/limiter/` (ex: `memory_strategy.go`)
2. Implemente a interface `Strategy`
3. No `cmd/server/main.go`, troque a instanciacao:

```go
// De:
strategy := limiter.NewRedisStrategy(rdb)

// Para:
strategy := limiter.NewMemoryStrategy()
```

### Fluxo da requisicao

```
Request → Middleware → Tem header API_KEY?
                       ├─ SIM → key = "token:<valor>", limit = RATE_LIMIT_TOKEN
                       └─ NAO → key = "ip:<endereco>", limit = RATE_LIMIT_IP
                    → Limiter.Allow(key, limit)
                       ├─ Bloqueado? → 429 + mensagem
                       ├─ Contador <= limit → next handler (200)
                       └─ Contador > limit → bloqueia por BLOCK_DURATION_SECONDS → 429
```
