package hip4

import (
	"errors"
	"strconv"
	"testing"
)

func TestDecimalExactOperations(t *testing.T) {
	d, err := ParseDecimal("-000.1200")
	if err != nil || d != "-000.1200" {
		t.Fatalf("parse = %q, %v", d, err)
	}
	if got, err := d.Cmp("-0.12"); got != 0 || err != nil {
		t.Fatalf("cmp = %d, %v", got, err)
	}
	large := Decimal("999999999999999999999999.00001")
	for _, tc := range []struct {
		name      string
		op        func(Decimal) (Decimal, error)
		arg, want Decimal
	}{
		{"add", large.Add, "0.99999", "1000000000000000000000000"},
		{"sub", d.Sub, "-0.120000000000000000001", "0.000000000000000000001"},
		{"mul", d.Mul, "0.0001", "-0.000012"},
		{"zero", Decimal("-0.000").Mul, "2", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := tc.op(tc.arg); got != tc.want || err != nil {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			if _, err := tc.op("NaN"); !errors.Is(err, ErrInvalidDomainModel) {
				t.Fatalf("invalid operand = %v", err)
			}
		})
	}
	if _, err := ParseDecimal("1e-9"); !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("invalid parse = %v", err)
	}
}

func TestDecimalDivision(t *testing.T) {
	for _, tc := range []struct {
		n, d  Decimal
		scale int
		mode  RoundingMode
		want  Decimal
		err   error
	}{
		{"1", "8", 5, RoundExact, "0.12500", nil},
		{"1", "3", 2, RoundExact, "", ErrInexactDivision},
		{"1", "0", 2, RoundExact, "", ErrDivisionByZero},
		{"1", "1", -1, RoundExact, "", ErrDecimalScale},
		{"1", "1", MaxDivisionScale + 1, RoundExact, "", ErrDecimalScale},
		{"1", "1", 1, 255, "", ErrRoundingMode},
		{"-1", "3", 2, RoundTowardZero, "-0.33", nil},
		{"-1", "3", 2, RoundFloor, "-0.34", nil},
		{"-1", "3", 2, RoundCeiling, "-0.33", nil},
		{"1", "3", 2, RoundFloor, "0.33", nil},
		{"1", "3", 2, RoundCeiling, "0.34", nil},
		{"1", "8", 2, RoundHalfEven, "0.12", nil},
		{"-3", "8", 2, RoundHalfEven, "-0.38", nil},
		{"7", "8", 1, RoundHalfEven, "0.9", nil},
		{"-1", "8", 0, RoundHalfEven, "0", nil},
		{"1999", "2000", 3, RoundHalfEven, "1.000", nil},
	} {
		if got, err := tc.n.Quo(tc.d, tc.scale, tc.mode); got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s/%s scale=%d mode=%d = %q, %v; want %q, %v", tc.n, tc.d, tc.scale, tc.mode, got, err, tc.want, tc.err)
		}
	}
}

func FuzzDecimalSumRoundTrip(f *testing.F) {
	f.Add(int64(12345), int64(-9876), uint8(7))
	f.Fuzz(func(t *testing.T, a, b int64, scale uint8) {
		left := Decimal(strconv.FormatInt(a, 10))
		right, err := Decimal(strconv.FormatInt(b, 10)).Quo("1000", int(scale%20), RoundHalfEven)
		if err != nil {
			t.Fatal(err)
		}
		sum, err := left.Add(right)
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := sum.Sub(right)
		if err != nil || resolved != left {
			t.Fatalf("resolved = %q, %v; want %q", resolved, err, left)
		}
	})
}
