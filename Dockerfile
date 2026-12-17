FROM golang:1.26.12-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY sdk/ ./sdk/

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/outcomes-api \
    ./cmd/outcomes-api

FROM alpine:3.23

RUN apk add --no-cache ca-certificates \
    && addgroup -S kataret \
    && adduser -S -G kataret kataret

WORKDIR /app

COPY --from=builder /out/outcomes-api /app/outcomes-api

USER kataret

ENV PORT=8080

EXPOSE 8080

CMD ["sh", "-c", "exec /app/outcomes-api -addr 0.0.0.0:${PORT:-8080} -mode upstream -read-only=true"]
