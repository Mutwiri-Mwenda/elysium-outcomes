// Command elysium-streams is a separate loopback receiver for signed EVM observations.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
	"golang.org/x/time/rate"
)

const (
	maxBody = 4 << 20
	skew    = 300
	route   = "/webhooks/quicknode/elysium"
)

type receiver struct {
	db     *bolt.DB
	stream string
	token  []byte
	limit  *rate.Limiter
	slots  chan struct{}
}

func main() {
	if os.Getenv("QUICKNODE_STREAMS_ENABLED") != "true" {
		return
	}
	r, err := openIndex(".local/elysium-streams", os.Getenv("QUICKNODE_STREAM_ID"), os.Getenv("QUICKNODE_STREAM_TOKEN"))
	if err != nil {
		log.Fatal("cannot open stream index, check configuration and storage")
	}
	defer r.db.Close()
	server := http.Server{Addr: "127.0.0.1:8196", Handler: r, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
	if err := server.ListenAndServe(); err != nil {
		log.Print("stream listener stopped")
	}
}

func single(h http.Header, name string) string {
	if len(h.Values(name)) != 1 {
		return ""
	}
	return h.Get(name)
}

// QuickNode signs the uncompressed bytes, including whitespace.
func (r *receiver) authenticate(h http.Header, body []byte, now int64) (string, bool) {
	nonce := single(h, "X-QN-Nonce")
	ts := single(h, "X-QN-Timestamp")
	sig, e := hex.DecodeString(single(h, "X-QN-Signature"))
	if nonce == "" || len(nonce) > 256 || e != nil || len(sig) != sha256.Size {
		return "", false
	}
	stamp, e := strconv.ParseInt(ts, 10, 64)
	if e != nil || strconv.FormatInt(stamp, 10) != ts {
		return "", false
	}
	if len(ts) == 13 {
		stamp /= 1000
	} else if len(ts) != 10 {
		return "", false
	}
	if stamp < now-skew || stamp > now+skew {
		return "", false
	}
	mac := hmac.New(sha256.New, r.token)
	mac.Write([]byte(nonce + ts))
	mac.Write(body)
	return nonce, hmac.Equal(sig, mac.Sum(nil))
}

func (r *receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != route {
		w.WriteHeader(404)
		return
	}
	if req.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if !r.limit.Allow() {
		w.WriteHeader(429)
		return
	}
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	default:
		w.WriteHeader(503)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, req.Body, maxBody))
	if e != nil {
		w.WriteHeader(413)
		return
	}
	if len(req.Header.Values("Content-Encoding")) > 1 {
		w.WriteHeader(415)
		return
	}
	switch strings.ToLower(req.Header.Get("Content-Encoding")) {
	case "", "identity":
	case "gzip":
		z, e := gzip.NewReader(bytes.NewReader(raw))
		if e != nil {
			w.WriteHeader(400)
			return
		}
		defer z.Close()
		raw, e = io.ReadAll(io.LimitReader(z, maxBody+1))
		if len(raw) > maxBody {
			w.WriteHeader(413)
			return
		}
		if e != nil {
			w.WriteHeader(400)
			return
		}
	default:
		w.WriteHeader(415)
		return
	}
	now := time.Now().Unix()
	nonce, ok := r.authenticate(req.Header, raw, now)
	if !ok {
		w.WriteHeader(401)
		return
	}
	batch, ok := decodeBatch(raw, r.stream)
	if !ok {
		w.WriteHeader(400)
		return
	}
	if req.Context().Err() != nil {
		w.WriteHeader(408)
		return
	}
	err := r.ingest(batch, nonce, sha256.Sum256(raw), now)
	switch {
	case err == nil:
		w.WriteHeader(200)
	case errors.Is(err, errConflict):
		w.WriteHeader(409)
	default:
		w.WriteHeader(503)
	}
}
