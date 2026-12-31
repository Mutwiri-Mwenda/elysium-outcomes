package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	bolt "go.etcd.io/bbolt"
	"golang.org/x/time/rate"
)

const window = 512

var (
	errConflict  = errors.New("conflicting or noncontiguous delivery")
	blocks       = []byte("blocks")
	transactions = []byte("transactions")
	nonces       = []byte("nonces")
	expiry       = []byte("expiry")
	metadata     = []byte("metadata")
)

func openIndex(dir, stream, token string) (*receiver, error) {
	if strings.TrimSpace(stream) == "" || stream != strings.TrimSpace(stream) || len(stream) > 128 || strings.TrimSpace(token) == "" || token != strings.TrimSpace(token) {
		return nil, errors.New("missing stream configuration")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	path := filepath.Join(dir, "index.db")
	info, err := os.Lstat(path)
	fresh := os.IsNotExist(err)
	if !fresh && (err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Mode().Perm()&0077 != 0) {
		return nil, errConflict
	}
	db, e := bolt.Open(path, 0600, &bolt.Options{Timeout: time.Second})
	if e != nil {
		return nil, e
	}
	e = db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{blocks, transactions, nonces, expiry, metadata} {
			if !fresh && tx.Bucket(name) == nil {
				return errConflict
			}
			if _, e := tx.CreateBucketIfNotExists(name); e != nil {
				return e
			}
		}
		meta := tx.Bucket(metadata)
		source := []byte("quicknode/" + network + "/block/" + stream)
		key := []byte("source")
		if old := meta.Get(key); (old != nil || !fresh) && !bytes.Equal(old, source) {
			return errConflict
		}
		return meta.Put(key, source)
	})
	if e != nil {
		db.Close()
		return nil, e
	}
	return &receiver{db, stream, []byte(token), rate.NewLimiter(10, 8), make(chan struct{}, 4)}, nil
}

func key(n uint64) []byte { return binary.BigEndian.AppendUint64(nil, n) }

// A successful retry is acknowledged without replaying a previously displaced branch.
func (r *receiver) ingest(b batch, nonce string, digest [32]byte, now int64) error {
	return r.db.Update(func(tx *bolt.Tx) error {
		ids, expires := tx.Bucket(nonces), tx.Bucket(expiry)
		for range 64 {
			k, _ := expires.Cursor().First()
			if k == nil || binary.BigEndian.Uint64(k) >= uint64(now) {
				break
			}
			if e := ids.Delete(k[8:]); e != nil {
				return e
			}
			if e := expires.Delete(k); e != nil {
				return e
			}
		}
		id := sha256.Sum256([]byte(nonce))
		if prev := ids.Get(id[:]); prev != nil {
			if bytes.Equal(prev, digest[:]) {
				return nil
			}
			return errConflict
		}
		for _, v := range b.Data {
			if e := apply(tx, b, v); e != nil {
				return e
			}
		}
		if e := ids.Put(id[:], digest[:]); e != nil {
			return e
		}
		return expires.Put(append(key(uint64(now+2*skew)), id[:]...), []byte{1})
	})
}

// The highest big-endian block key and its hash form the durable checkpoint.
// The transaction index maps each hash to its height and position in that block.
func apply(tx *bolt.Tx, b batch, v block) error {
	chain, index := tx.Bucket(blocks), tx.Bucket(transactions)
	n, _ := elysium.Quantity(v.Number)
	encoded, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if old := chain.Get(key(n)); old != nil {
		if bytes.Equal(old, encoded) {
			return nil
		}
		var displaced block
		if json.Unmarshal(old, &displaced) != nil {
			return errConflict
		}
		matched := false
		for _, orphan := range b.Metadata.Reorgs {
			if orphan.Height == n && orphan.Hash == displaced.Hash {
				matched = true
			}
		}
		if !matched || displaced.Hash == v.Hash || v.ParentHash != displaced.ParentHash {
			return errConflict
		}
		// Invalidate the entire orphan suffix, including transactions omitted by the replacement.
		for {
			k, raw := chain.Cursor().Last()
			if k == nil || binary.BigEndian.Uint64(k) < n {
				break
			}
			if e := remove(chain, index, k, raw); e != nil {
				return e
			}
		}
	}
	if k, raw := chain.Cursor().Last(); k != nil {
		var parent block
		if binary.BigEndian.Uint64(k)+1 != n || json.Unmarshal(raw, &parent) != nil || parent.Hash != v.ParentHash {
			return errConflict
		}
	}
	for j, t := range v.Transactions {
		if index.Get([]byte(t.Hash)) != nil {
			return errConflict
		}
		if e := index.Put([]byte(t.Hash), binary.BigEndian.AppendUint32(key(n), uint32(j))); e != nil {
			return e
		}
	}
	if e := chain.Put(key(n), encoded); e != nil {
		return e
	}
	if k, raw := chain.Cursor().First(); n-binary.BigEndian.Uint64(k) >= window {
		return remove(chain, index, k, raw)
	}
	return nil
}

func remove(chain, index *bolt.Bucket, k, raw []byte) error {
	var v block
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	for _, t := range v.Transactions {
		if e := index.Delete([]byte(t.Hash)); e != nil {
			return e
		}
	}
	return chain.Delete(k)
}
