package main

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
	"golang.org/x/time/rate"
)

const secret = "fixture-token"

func fixture(t *testing.T, dir string) *receiver {
	t.Helper()
	r, e := openIndex(dir, "fixture", secret)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { r.db.Close() })
	return r
}
func hexHash(n int) string { return fmt.Sprintf("0x%064x", n) }
func evm(n, h, parent, tx int) string {
	return fmt.Sprintf(`{"number":"0x%x","timestamp":"0x12","hash":%q,"parentHash":%q,
 "transactions":[{"hash":%q,"blockHash":%q,"blockNumber":"0x%x","transactionIndex":"0x0","chainId":"0x1863d","input":"discard-this","r":"discard-this"}]}`, n, hexHash(h), hexHash(parent), hexHash(tx), hexHash(h), n)
}
func payload(data string) string {
	return `{"metadata":{"dataset":"block","network":"elysium-mainnet","stream_id":"fixture","reorgs":null},"data":[` + data + `]}`
}
func signed(raw, nonce string, stamp int64, compressed bool) *http.Request {
	var buf bytes.Buffer
	if compressed {
		w := gzip.NewWriter(&buf)
		w.Write([]byte(raw))
		w.Close()
	} else {
		buf.WriteString(raw)
	}
	req := httptest.NewRequest("POST", route, &buf)
	if compressed {
		req.Header.Set("Content-Encoding", "gzip")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s%d%s", nonce, stamp, raw)
	req.Header.Set("X-QN-Signature", fmt.Sprintf("%x", mac.Sum(nil)))
	req.Header.Set("X-QN-Timestamp", fmt.Sprint(stamp))
	req.Header.Set("X-QN-Nonce", nonce)
	return req
}
func send(t *testing.T, r *receiver, req *http.Request, want int) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("got %d want %d", w.Code, want)
	}
}
func TestSignatureAndLimits(t *testing.T) {
	r := fixture(t, t.TempDir())
	now := time.Now().Unix()
	raw := payload(evm(10, 10, 9, 51))
	request := func() *http.Request { return signed(raw, "test", now, false) }
	bad := request()
	bad.Header.Set("X-QN-Nonce", "tamper")
	send(t, r, bad, 401)
	bad = request()
	bad.Header.Add("X-QN-Signature", "extra")
	send(t, r, bad, 401)
	bad = request()
	bad.Header.Del("X-QN-Signature")
	send(t, r, bad, 401)
	for _, offset := range []int64{-600, 600} {
		send(t, r, signed(raw, "test", now+offset, false), 401)
	}
	send(t, r, signed(raw, "test", now, true), 200)
	oversized := strings.Repeat(" ", maxBody+1)
	send(t, r, signed(oversized, "plain", now, false), 413)
	send(t, r, signed(oversized, "gzip", now, true), 413)
	r.limit = rate.NewLimiter(0, 1)
	for range cap(r.slots) {
		r.slots <- struct{}{}
	}
	send(t, r, request(), 503)
	send(t, r, request(), 429)
}
func TestPayloadScope(t *testing.T) {
	raw := payload(evm(10, 10, 9, 51))
	for _, pair := range [][2]string{
		{"fixture", "other"}, {"elysium-mainnet", "ethereum-mainnet"}, {`"block"`, `"transactions"`},
		{"0x1863d", "0x1"}, {`"transactionIndex":"0x0"`, `"transactionIndex":"0x1"`},
		{`"blockNumber":"0xa"`, `"blockNumber":"0xb"`},
		{`"dataset"`, `"dataset":"x","dataset"`},
	} {
		if _, ok := decodeBatch([]byte(strings.Replace(raw, pair[0], pair[1], 1)), "fixture"); ok {
			t.Fatal(pair)
		}
	}
	if _, ok := decodeBatch([]byte(payload(strings.Repeat(evm(10, 10, 9, 51)+",", 32)+evm(10, 10, 9, 51))), "fixture"); ok {
		t.Fatal("oversized batch")
	}
}

func TestCheckpointReplayAndReorg(t *testing.T) {
	dir := t.TempDir()
	r := fixture(t, dir)
	post := func(nonce, raw string, want int) {
		t.Helper()
		send(t, r, signed(raw, nonce, time.Now().Unix(), false), want)
	}
	initial := payload(evm(10, 10, 9, 51) + "," + evm(11, 11, 10, 52) + "," + evm(12, 12, 11, 53))
	post("original", initial, 200)
	post("retry", initial, 200)
	if e := r.db.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e := openIndex(dir, "other", secret); e == nil {
		t.Fatal("stream rebinding")
	}
	r = fixture(t, dir)
	replacement := payload(evm(11, 21, 10, 54))
	post("original", replacement, 409)
	post("missing-proof", replacement, 409)
	post("gap", payload(evm(14, 14, 12, 55)), 409)
	post("bad-parent", payload(evm(13, 13, 19, 55)), 409)
	reorg := func(raw string) string {
		return strings.Replace(raw, "null", fmt.Sprintf(`[{"block_number":11,"block_hash":%q,"block_timestamp":"18"}]`, hexHash(11)), 1)
	}
	post("rollback", reorg(payload(evm(11, 21, 10, 54)+","+evm(12, 22, 21, 51))), 409)
	post("replace", reorg(replacement), 200)
	post("original", initial, 200)
	post("stale", initial, 409)
	if e := r.db.View(func(tx *bolt.Tx) error {
		k, raw := tx.Bucket(blocks).Cursor().Last()
		index := tx.Bucket(transactions)
		if binary.BigEndian.Uint64(k) != 11 || !bytes.Contains(raw, []byte(hexHash(21))) || bytes.Contains(raw, []byte("discard-this")) || index.Get([]byte(hexHash(52))) != nil || index.Get([]byte(hexHash(53))) != nil || index.Get([]byte(hexHash(51))) == nil || binary.BigEndian.Uint64(index.Get([]byte(hexHash(54)))) != 11 {
			t.Error("incorrect canonical index")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestDisabledByDefault(t *testing.T) {
	t.Setenv("QUICKNODE_STREAMS_ENABLED", "")
	t.Chdir(t.TempDir())
	main()
	if _, err := os.Stat(".local"); !os.IsNotExist(err) {
		t.Fatal("disabled receiver touched storage")
	}
}

func TestRetentionAndNonceExpiry(t *testing.T) {
	r := fixture(t, t.TempDir())
	for i := 0; i <= window; i += 32 {
		var parts []string
		for n := i; n < i+32 && n <= window; n++ {
			parts = append(parts, evm(n, n+1, n, n+1000))
		}
		raw := []byte(payload(strings.Join(parts, ",")))
		b, ok := decodeBatch(raw, "fixture")
		if !ok {
			t.Fatal("bad batch", i)
		}
		if err := r.ingest(b, fmt.Sprint(i), sha256.Sum256(raw), int64(i)*30); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.db.View(func(tx *bolt.Tx) error {
		chain := tx.Bucket(blocks)
		if chain.Get(key(0)) != nil || chain.Get(key(1)) == nil || chain.Get(key(window)) == nil || tx.Bucket(transactions).Get([]byte(hexHash(1000))) != nil || tx.Bucket(nonces).Stats().KeyN != 1 {
			t.Error("retention failed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRefuseUnsafeRestore(t *testing.T) {
	for _, damage := range []string{"missing source", "missing replay state", "empty file", "shared permissions", "blank token"} {
		t.Run(damage, func(t *testing.T) {
			dir := t.TempDir()
			r := fixture(t, dir)
			if err := r.db.Update(func(tx *bolt.Tx) error {
				switch damage {
				case "missing source":
					return tx.Bucket(metadata).Delete([]byte("source"))
				case "missing replay state":
					return tx.DeleteBucket(nonces)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := r.db.Close(); err != nil {
				t.Fatal(err)
			}
			token := secret
			switch damage {
			case "empty file":
				if err := os.Truncate(dir+"/index.db", 0); err != nil {
					t.Fatal(err)
				}
			case "shared permissions":
				if err := os.Chmod(dir+"/index.db", 0644); err != nil {
					t.Fatal(err)
				}
			case "blank token":
				token = " "
			}
			if reopened, err := openIndex(dir, "fixture", token); err == nil {
				reopened.db.Close()
				t.Fatal("unsafe startup")
			}
		})
	}
}
