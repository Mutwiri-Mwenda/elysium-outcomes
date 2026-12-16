package hip4

import (
	"fmt"
	"strings"
	"testing"
)

func FuzzAcceptanceOracle(f *testing.F) {
	f.Add(int16(-25), int16(10))
	f.Fuzz(func(t *testing.T, x, y int16) {
		a, b := int64(x), int64(y)
		text := func(n int64, scale int) Decimal {
			sign := ""
			if n < 0 {
				sign = "-"
				n = -n
			}
			factor := int64(1)
			for range scale {
				factor *= 10
			}
			return Decimal(fmt.Sprintf("%s%d.%0*d", sign, n/factor, scale, n%factor))
		}
		left, right := text(a, 2), text(b, 2)
		cmp, err := left.Cmp(right)
		if err != nil || (cmp < 0) != (a < b) || (cmp > 0) != (a > b) {
			t.Fatal("comparison")
		}
		product, err := left.Mul(right)
		if err != nil {
			t.Fatal(err)
		}
		want := text(a*b, 4)
		if order, err := product.Cmp(want); order != 0 || err != nil {
			t.Fatal(product, want, err)
		}
		sum, err := left.Add(right)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := sum.Sub(right)
		if err != nil {
			t.Fatal(err)
		}
		if order, _ := restored.Cmp(left); order != 0 {
			t.Fatal("sum inverse")
		}
		if a >= 0 && a <= 100 {
			complement, err := SettlementFraction(left).Complement()
			if err != nil {
				t.Fatal(err)
			}
			if order, _ := Decimal(complement).Cmp(text(100-a, 2)); order != 0 {
				t.Fatal("complement")
			}
		}
		if b == 0 {
			return
		}
		q, r := a*100/b, a*100%b
		step := int64(1)
		if (a < 0) != (b < 0) {
			step = -1
		}
		abs := func(v int64) int64 {
			if v < 0 {
				return -v
			}
			return v
		}
		for _, mode := range []RoundingMode{RoundExact, RoundTowardZero, RoundFloor, RoundCeiling, RoundHalfEven} {
			expected := q
			got, err := left.Quo(right, 2, mode)
			if r != 0 {
				if mode == RoundExact {
					if err != ErrInexactDivision {
						t.Fatal(err)
					}
					continue
				}
				twice := 2 * abs(r)
				if mode == RoundFloor && step < 0 || mode == RoundCeiling && step > 0 || mode == RoundHalfEven && (twice > abs(b) || twice == abs(b) && q%2 != 0) {
					expected += step
				}
			}
			if err != nil || got != text(expected, 2) {
				t.Fatal(left, right, mode, got, text(expected, 2), err)
			}
		}
		if left != text(a, 2) || right != text(b, 2) {
			t.Fatal("operand mutation")
		}
	})
}

func TestAcceptanceResourceBounds(t *testing.T) {
	largest := Decimal(strings.Repeat("9", MaxDecimalDigits))
	if err := largest.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, op := range []func() (Decimal, error){
		func() (Decimal, error) { return ParseDecimal(string(largest) + "0") },
		func() (Decimal, error) { return largest.Add("1") },
		func() (Decimal, error) { return largest.Mul(largest) },
		func() (Decimal, error) { return largest.Quo("1", 1, RoundExact) },
	} {
		if _, err := op(); err == nil {
			t.Fatal("expected bound error")
		}
	}
}

func BenchmarkAcceptance(b *testing.B) {
	a, c := Decimal("0.50545"), Decimal("99999.125")
	book := OrderBook{Levels: [2][]BookLevel{{{Price: a, Quantity: c}}, {{Price: "0.59192", Quantity: "3"}}}}
	operations := []struct {
		name string
		op   func() error
	}{
		{"parse", func() error { _, e := ParseDecimal(string(a)); return e }},
		{"add", func() error { _, e := a.Add(c); return e }},
		{"subtract", func() error { _, e := a.Sub(c); return e }},
		{"multiply", func() error { _, e := a.Mul(c); return e }},
		{"compare", func() error { _, e := a.Cmp(c); return e }},
		{"divide128", func() error { _, e := a.Quo("3", 128, RoundHalfEven); return e }},
		{"quantize", func() error { _, e := a.Quo("1", 3, RoundHalfEven); return e }},
		{"spread", func() error { _, e := book.AbsoluteSpread(); return e }},
		{"depth", func() error { _, e := book.Depth(BookBid); return e }},
		{"complement", func() error { _, e := SettlementFraction(a).Complement(); return e }},
	}
	for _, operation := range operations {
		b.Run(operation.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if e := operation.op(); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

func FuzzAcceptanceLaws(f *testing.F) {
	f.Add(int32(1), int32(-2), int32(3))
	f.Fuzz(func(t *testing.T, x, y, z int32) {
		a, b, c := Decimal(fmt.Sprint(x)), Decimal(fmt.Sprint(y)), Decimal(fmt.Sprint(z))
		must := func(d Decimal, e error) Decimal {
			t.Helper()
			if e != nil {
				t.Fatal(e)
			}
			return d
		}
		eq := func(a, b Decimal) {
			t.Helper()
			if a != b {
				t.Fatal(a, b)
			}
		}
		eq(must(a.Add(b)), must(b.Add(a)))
		eq(must(must(a.Add(b)).Add(c)), must(a.Add(must(b.Add(c)))))
		eq(must(a.Add("0")), a)
		eq(must(a.Sub(a)), "0")
		eq(must(a.Mul(b)), must(b.Mul(a)))
		eq(must(a.Mul("1")), a)
		eq(must(a.Mul("0")), "0")
		eq(must(a.Mul(must(b.Add(c)))), must(must(a.Mul(b)).Add(must(a.Mul(c)))))
		ab, _ := a.Cmp(b)
		ba, _ := b.Cmp(a)
		bc, _ := b.Cmp(c)
		ac, _ := a.Cmp(c)
		if ab != -ba || ab <= 0 && bc <= 0 && ac > 0 {
			t.Fatal("comparison law")
		}
	})
}
