package hip4

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strconv"
	"testing"
)

func TestOutcomeEncodingEvidence(t *testing.T) {
	for _, tt := range []struct {
		id       OutcomeID
		side     SideIndex
		encoding OutcomeEncoding
		coin     Coin
		token    OutcomeToken
		asset    AssetID
	}{
		{1, Side0, 10, "#10", "+10", 100000010},
		{62958, Side0, 629580, "#629580", "+629580", 100629580},
		{62958, Side1, 629581, "#629581", "+629581", 100629581},
	} {
		got, err := EncodeOutcome(tt.id, tt.side)
		if err != nil || got != tt.encoding {
			t.Fatalf("encoding = %d, %v, want %d", got, err, tt.encoding)
		}
		coin, coinErr := got.Coin()
		token, tokenErr := got.Token()
		asset, assetErr := got.Asset()
		if coin != tt.coin || token != tt.token || asset != tt.asset || errors.Join(coinErr, tokenErr, assetErr) != nil {
			t.Fatalf("representations = %q %q %d, want %q %q %d", coin, token, asset, tt.coin, tt.token, tt.asset)
		}
		if tt.id == 62958 {
			var book struct{ Coin Coin }
			if err := json.Unmarshal(readDomainFixture(t, "orderbook-"+strconv.FormatUint(uint64(got), 10)+".json"), &book); err != nil || book.Coin != coin {
				t.Fatalf("book coin = %q, %v, want %q", book.Coin, err, coin)
			}
		}
	}
	var balances struct{ Balances []SpotBalance }
	if err := json.Unmarshal(readDomainFixture(t, "balances/0x78470985799157ab11fa2e123863f8780ac60677.json"), &balances); err != nil {
		t.Fatal(err)
	}
	for _, entry := range balances.Balances {
		if entry.Coin == "+14911" {
			id, side, err := DecodeOutcomeToken(OutcomeToken(entry.Coin))
			if err != nil || id != 1491 || side != Side1 {
				t.Fatalf("balance token decoded as %d/%d, %v", id, side, err)
			}
			return
		}
	}
	t.Fatal("historical token example is missing")
}

func TestOutcomeEncodingBoundaries(t *testing.T) {
	for _, test := range []struct {
		id   OutcomeID
		side SideIndex
	}{
		{0, 0}, {0, 1}, {1, 0}, {1, 1}, {9007199254740993, 1},
		{OutcomeID((math.MaxUint64 - uint64(OutcomeAssetOffset)) / 10), 1},
		{OutcomeID((math.MaxUint64-uint64(OutcomeAssetOffset))/10 + 1), 0},
		{math.MaxUint64 / 10, 1}, {math.MaxUint64/10 + 1, 0}, {math.MaxUint64, 1},
		{1, 2}, {1, 255},
	} {
		checkOutcomeEncoding(t, uint64(test.id), uint8(test.side))
	}
	for _, input := range []string{"", "10", "+10", "@10", "＃10"} {
		if _, _, err := DecodeOutcomeCoin(Coin(input)); !errors.Is(err, ErrOutcomeIdentifierPrefix) {
			t.Errorf("%q: got %v, want prefix error", input, err)
		}
	}
	for _, input := range []string{"#", "#00", "#01", "#-10", "#+10", "#1.0", "#1e1", "#１０", "# 10", "#10 ", "#10\n"} {
		if _, _, err := DecodeOutcomeCoin(Coin(input)); !errors.Is(err, ErrInvalidOutcomeEncoding) {
			t.Errorf("%q: got %v, want encoding error", input, err)
		}
	}
	if _, _, err := DecodeOutcomeCoin("#18446744073709551616"); !errors.Is(err, ErrOutcomeIdentifierOverflow) {
		t.Fatalf("overflow text: %v", err)
	}
	if _, _, err := DecodeOutcomeCoin("#12"); !errors.Is(err, ErrInvalidOutcomeSide) || !errors.Is(err, ErrInvalidOutcomeEncoding) {
		t.Fatalf("invalid side digit: %v", err)
	}
	if _, _, err := DecodeOutcomeToken("#10"); !errors.Is(err, ErrOutcomeIdentifierPrefix) {
		t.Fatalf("coin accepted as token: %v", err)
	}
	if _, _, err := DecodeOutcomeAsset(OutcomeAssetOffset - 1); !errors.Is(err, ErrOutcomeIdentifierNamespace) {
		t.Fatalf("below offset: %v", err)
	}
	for _, convert := range []func() error{
		func() error { _, err := OutcomeEncoding(9).Coin(); return err },
		func() error { _, err := OutcomeEncoding(9).Token(); return err },
		func() error { _, err := OutcomeEncoding(9).Asset(); return err },
	} {
		if err := convert(); !errors.Is(err, ErrInvalidOutcomeEncoding) {
			t.Fatalf("invalid numeric encoding accepted: %v", err)
		}
	}
}

func checkOutcomeEncoding(t *testing.T, id uint64, side uint8) {
	t.Helper()
	got, err := EncodeOutcome(OutcomeID(id), SideIndex(side))
	if side > 1 {
		if !errors.Is(err, ErrInvalidOutcomeSide) {
			t.Fatalf("expected invalid side, got %v", err)
		}
		return
	}
	want := new(big.Int).SetUint64(id)
	want.Mul(want, big.NewInt(10)).Add(want, big.NewInt(int64(side)))
	if !want.IsUint64() {
		if !errors.Is(err, ErrOutcomeIdentifierOverflow) {
			t.Fatalf("unreported numeric overflow for %d/%d: %v", id, side, err)
		}
		return
	}
	if err != nil || uint64(got) != want.Uint64() {
		t.Fatalf("encoding %d/%d = %d, %v, want %v", id, side, got, err, want)
	}
	verify := func(outcome OutcomeID, decodedSide SideIndex, err error) {
		t.Helper()
		if uint64(outcome) != id || uint8(decodedSide) != side || err != nil {
			t.Fatalf("round trip %d/%d recovered %d/%d, %v", id, side, outcome, decodedSide, err)
		}
	}
	verify(got.Decode())
	coin, err := got.Coin()
	if err != nil || string(coin) != "#"+want.String() {
		t.Fatalf("coin = %q, %v", coin, err)
	}
	verify(DecodeOutcomeCoin(coin))
	token, err := got.Token()
	if err != nil || string(token) != "+"+want.String() {
		t.Fatalf("token = %q, %v", token, err)
	}
	verify(DecodeOutcomeToken(token))
	asset, err := got.Asset()
	want.Add(want, big.NewInt(100000000))
	if !want.IsUint64() {
		if !errors.Is(err, ErrOutcomeIdentifierOverflow) {
			t.Fatalf("unreported asset overflow: %v", err)
		}
		return
	}
	if err != nil || uint64(asset) != want.Uint64() {
		t.Fatalf("asset = %d, %v, want %v", asset, err, want)
	}
	verify(DecodeOutcomeAsset(asset))
}

func FuzzOutcomeEncoding(f *testing.F) {
	f.Add(uint64(62958), uint8(1), "#629581")
	f.Add(uint64(math.MaxUint64/10), uint8(1), "+18446744073709551611")
	f.Add(uint64(0), uint8(0), "#0")
	f.Add(uint64(math.MaxUint64), uint8(9), "#01")
	f.Fuzz(func(t *testing.T, id uint64, side uint8, raw string) {
		checkOutcomeEncoding(t, id, side)
		outcome, index, err := DecodeOutcomeCoin(Coin(raw))
		if err == nil {
			encoded, _ := EncodeOutcome(outcome, index)
			canonical, _ := encoded.Coin()
			if string(canonical) != raw {
				t.Fatalf("noncanonical coin accepted")
			}
		}
		outcome, index, err = DecodeOutcomeToken(OutcomeToken(raw))
		if err == nil {
			encoded, _ := EncodeOutcome(outcome, index)
			canonical, _ := encoded.Token()
			if string(canonical) != raw {
				t.Fatalf("noncanonical token accepted")
			}
		}
	})
}

func BenchmarkOutcomeEncoding(b *testing.B) {
	for b.Loop() {
		encoded, _ := EncodeOutcome(62958, Side1)
		coin, _ := encoded.Coin()
		_, _, _ = DecodeOutcomeCoin(coin)
	}
}
