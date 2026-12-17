FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/factory-api ./cmd/server

FROM alpine:3.21

RUN adduser -D -H -u 10001 appuser && mkdir -p /app/data && chown -R appuser:appuser /app

WORKDIR /app
COPY --from=builder /out/factory-api /app/factory-api

USER appuser

ENV PORT=8080 \
    DATABASE_PATH=/app/data/factory_campus.db \
    SEED_DEMO=true

EXPOSE 8080

ENTRYPOINT ["/app/factory-api"]
