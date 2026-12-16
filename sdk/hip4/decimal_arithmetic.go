package hip4

import (
	"errors"
	"math/big"
	"strings"
)

var (
	// ErrDivisionByZero identifies division by numerical zero.
	ErrDivisionByZero = errors.New("decimal division by zero")
	// ErrDecimalScale identifies a requested division scale outside SDK resource bounds.
	ErrDecimalScale = errors.New("division scale outside supported range")
	// ErrRoundingMode identifies an unsupported rounding policy.
	ErrRoundingMode = errors.New("invalid decimal rounding mode")
	// ErrInexactDivision identifies a nonzero remainder under RoundExact.
	ErrInexactDivision = errors.New("decimal quotient requires rounding")
)

// MaxDivisionScale bounds resources for caller-requested division precision.
// Exact arithmetic and the Decimal wire representation have no fixed scale.
const MaxDivisionScale = 128

// RoundingMode controls how Quo handles digits beyond its requested scale.
type RoundingMode uint8

const (
	// RoundExact rejects a quotient that cannot be represented at the requested scale.
	RoundExact RoundingMode = iota // Return ErrInexactDivision if digits would be lost.
	// RoundTowardZero discards fractional remainder toward zero.
	RoundTowardZero
	// RoundFloor rounds toward negative infinity.
	RoundFloor
	// RoundCeiling rounds toward positive infinity.
	RoundCeiling
	// RoundHalfEven rounds nearest, choosing the even retained digit at an exact tie.
	RoundHalfEven
)

// ParseDecimal validates exact fixed-point text and preserves its spelling.
func ParseDecimal(text string) (Decimal, error) {
	d := Decimal(text)
	if err := d.Validate(); err != nil {
		return "", err
	}
	return d, nil
}

func decimalRat(d Decimal) (*big.Rat, int, error) {
	if err := d.Validate(); err != nil {
		return nil, 0, err
	}
	r, ok := new(big.Rat).SetString(d.String())
	if !ok {
		return nil, 0, modelError("", "could not represent fixed-point decimal")
	}
	_, fraction, _ := strings.Cut(d.String(), ".")
	return r, len(fraction), nil
}

func decimalOperands(a, b Decimal) (left, right *big.Rat, leftScale, rightScale int, err error) {
	left, leftScale, err = decimalRat(a)
	if err == nil {
		right, rightScale, err = decimalRat(b)
	}
	return
}

func canonicalDecimal(text string) (Decimal, error) {
	if strings.Contains(text, ".") {
		text = strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
	}
	if text == "-0" {
		return "0", nil
	}
	return ParseDecimal(text)
}

// Cmp compares two numeric values and returns -1, 0, or +1.
func (d Decimal) Cmp(other Decimal) (int, error) {
	a, b, _, _, err := decimalOperands(d, other)
	if err != nil {
		return 0, err
	}
	return a.Cmp(b), nil
}

// Add returns the exact sum in canonical decimal form.
func (d Decimal) Add(other Decimal) (Decimal, error) {
	a, b, sa, sb, err := decimalOperands(d, other)
	if err != nil {
		return "", err
	}
	return canonicalDecimal(a.Add(a, b).FloatString(max(sa, sb)))
}

// Sub returns the exact difference in canonical decimal form.
func (d Decimal) Sub(other Decimal) (Decimal, error) {
	a, b, sa, sb, err := decimalOperands(d, other)
	if err != nil {
		return "", err
	}
	return canonicalDecimal(a.Sub(a, b).FloatString(max(sa, sb)))
}

// Mul returns the exact product in canonical decimal form.
func (d Decimal) Mul(other Decimal) (Decimal, error) {
	a, b, sa, sb, err := decimalOperands(d, other)
	if err != nil {
		return "", err
	}
	return canonicalDecimal(a.Mul(a, b).FloatString(sa + sb))
}

// Quo divides with a caller-selected number of fractional digits and rounding
// mode. The result retains exactly scale fractional digits.
func (d Decimal) Quo(divisor Decimal, scale int, mode RoundingMode) (Decimal, error) {
	if scale < 0 || scale > MaxDivisionScale {
		return "", ErrDecimalScale
	}
	if mode > RoundHalfEven {
		return "", ErrRoundingMode
	}
	a, b, _, _, err := decimalOperands(d, divisor)
	if err != nil {
		return "", err
	}
	if b.Sign() == 0 {
		return "", ErrDivisionByZero
	}
	a.Quo(a, b)
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	numerator := new(big.Int).Mul(a.Num(), factor)
	var quotient, remainder big.Int
	quotient.QuoRem(numerator, a.Denom(), &remainder)
	if remainder.Sign() != 0 {
		switch mode {
		case RoundExact:
			return "", ErrInexactDivision
		case RoundFloor:
			if a.Sign() < 0 {
				quotient.Sub(&quotient, big.NewInt(1))
			}
		case RoundCeiling:
			if a.Sign() > 0 {
				quotient.Add(&quotient, big.NewInt(1))
			}
		case RoundHalfEven:
			twice := remainder.Abs(&remainder)
			twice.Lsh(twice, 1)
			cmp := twice.Cmp(a.Denom())
			if cmp > 0 || (cmp == 0 && quotient.Bit(0) != 0) {
				quotient.Add(&quotient, big.NewInt(int64(a.Sign())))
			}
		}
	}
	return ParseDecimal(a.SetFrac(&quotient, factor).FloatString(scale))
}
