FROM golang:1.26.12-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY sdk/ ./sdk/
RUN CGO_ENABLED=0 go build -tags production -trimpath -ldflags="-s -w" -o /api ./cmd/outcomes-api
RUN mkdir /data && test -s /etc/ssl/certs/ca-certificates.crt
FROM scratch
COPY --from=builder --chown=10001:10001 /data /data
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /api /api
USER 10001:10001
ENV PORT=8080 GOMEMLIMIT=384MiB GOMAXPROCS=2
EXPOSE 8080
ENTRYPOINT ["/api"]
