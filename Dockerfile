FROM golang:1.26.12-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY sdk/ ./sdk/
RUN CGO_ENABLED=0 go build -tags production -trimpath -ldflags="-s -w" -o /api ./cmd/outcomes-api
FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /data && chown 10001:10001 /data
COPY --from=builder /api /api
USER 10001:10001
ENV PORT=8080 GOMEMLIMIT=384MiB GOMAXPROCS=2
EXPOSE 8080
ENTRYPOINT ["/api"]
