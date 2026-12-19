package main

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
)

const network = "elysium-mainnet"

type block struct {
	Number, Hash, ParentHash, Timestamp string
	Transactions                        []struct{ Hash, BlockHash, BlockNumber, TransactionIndex, ChainID string }
}
type batch struct {
	Data     []block
	Metadata struct {
		Dataset, Network string
		Stream           string `json:"stream_id"`
		Reorgs           []struct {
			Height uint64 `json:"block_number"`
			Hash   string `json:"block_hash"`
		}
	}
}

func hash(s string) bool {
	if len(s) != 66 || s != strings.ToLower(s) {
		return false
	}
	_, err := elysium.Data(s)
	return err == nil
}

// Retain only EVM identifiers and timestamps. Never store calldata or signature fields.
func decodeBatch(raw []byte, stream string) (batch, bool) {
	var b batch
	if !utf8.Valid(raw) || !elysium.ValidJSON(raw, 16384) || json.Unmarshal(raw, &b) != nil {
		return b, false
	}
	m := b.Metadata
	if m.Network != network || m.Stream != stream || m.Dataset != "block" || len(b.Data) == 0 || len(b.Data) > 32 || len(m.Reorgs) > window {
		return b, false
	}
	seen := map[uint64]bool{}
	for _, old := range m.Reorgs {
		if seen[old.Height] || !hash(old.Hash) {
			return b, false
		}
		seen[old.Height] = true
	}
	var last uint64
	total := 0
	for i, v := range b.Data {
		n, e := elysium.Quantity(v.Number)
		_, te := elysium.Quantity(v.Timestamp)
		total += len(v.Transactions)
		if e != nil || te != nil || n == ^uint64(0) || !hash(v.Hash) || !hash(v.ParentHash) || v.Hash == v.ParentHash || v.Transactions == nil || len(v.Transactions) > 2048 || total > 4096 {
			return b, false
		}
		if i > 0 && (n != last+1 || v.ParentHash != b.Data[i-1].Hash) {
			return b, false
		}
		last = n
		for j, tx := range v.Transactions {
			idx, e := elysium.Quantity(tx.TransactionIndex)
			if e != nil || idx != uint64(j) || !hash(tx.Hash) || tx.BlockHash != v.Hash || tx.BlockNumber != v.Number {
				return b, false
			}
			if tx.ChainID != "" {
				id, e := elysium.Quantity(tx.ChainID)
				if e != nil || id != 99901 {
					return b, false
				}
			}
		}
	}
	return b, true
}
