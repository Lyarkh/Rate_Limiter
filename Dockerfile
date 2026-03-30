# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/server/main.go

# Final stage
FROM alpine:3.19

WORKDIR /app

COPY --from=builder /app/server .
COPY .env.example .env.example

# Copia .env se existir (para dev); em prod usar variaveis de ambiente
COPY .env* ./

EXPOSE 8080

CMD ["./server"]
