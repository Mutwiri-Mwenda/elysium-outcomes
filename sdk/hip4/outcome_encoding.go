package hip4

import (
	"errors"
	"math"
	"strconv"
)

// OutcomeAssetOffset is the offset in the documented HIP-4 asset formula.
const OutcomeAssetOffset AssetID = 100_000_000

var (
	// ErrInvalidOutcomeSide identifies an outcome side other than zero or one.
	ErrInvalidOutcomeSide = errors.New("invalid HIP-4 outcome side")
	// ErrInvalidOutcomeEncoding identifies a malformed numeric outcome encoding.
	ErrInvalidOutcomeEncoding = errors.New("invalid HIP-4 outcome encoding")
	// ErrOutcomeIdentifierPrefix identifies an identifier with the wrong textual namespace prefix.
	ErrOutcomeIdentifierPrefix = errors.New("invalid HIP-4 identifier prefix")
	// ErrOutcomeIdentifierOverflow identifies an identifier or checked encoding beyond uint64.
	ErrOutcomeIdentifierOverflow = errors.New("HIP-4 identifier exceeds uint64")
	// ErrOutcomeIdentifierNamespace identifies an asset below the outcome namespace offset.
	ErrOutcomeIdentifierNamespace = errors.New("asset ID is below the HIP-4 outcome offset")
)

// OutcomeToken is the +prefixed HIP-4 token name, distinct from a spot TokenID.
type OutcomeToken string

// OutcomeEncoding is the unsigned numeric encoding of an outcome and side.
// Zero structurally encodes outcome 0, side 0.
type OutcomeEncoding uint64

// EncodeOutcome applies the HIP-4 formula 10*outcome + side with checked
// arithmetic. Success establishes a representation, independent of market
// existence. Asset may still return an overflow error for a large encoding.
func EncodeOutcome(outcome OutcomeID, side SideIndex) (OutcomeEncoding, error) {
	if side > Side1 {
		return 0, ErrInvalidOutcomeSide
	}
	if uint64(outcome) > (math.MaxUint64-uint64(side))/10 {
		return 0, ErrOutcomeIdentifierOverflow
	}
	return OutcomeEncoding(uint64(outcome)*10 + uint64(side)), nil
}

// Decode recovers the pair if the numeric encoding ends in side 0 or 1.
func (e OutcomeEncoding) Decode() (OutcomeID, SideIndex, error) {
	side := SideIndex(e % 10)
	if side > Side1 {
		return 0, 0, errors.Join(ErrInvalidOutcomeEncoding, ErrInvalidOutcomeSide)
	}
	return OutcomeID(e / 10), side, nil
}

// Coin returns the canonical #prefixed representation.
func (e OutcomeEncoding) Coin() (Coin, error) {
	if _, _, err := e.Decode(); err != nil {
		return "", err
	}
	return Coin("#" + strconv.FormatUint(uint64(e), 10)), nil
}

// Token returns the canonical +prefixed token name.
func (e OutcomeEncoding) Token() (OutcomeToken, error) {
	if _, _, err := e.Decode(); err != nil {
		return "", err
	}
	return OutcomeToken("+" + strconv.FormatUint(uint64(e), 10)), nil
}

// Asset applies the outcome offset with checked arithmetic.
func (e OutcomeEncoding) Asset() (AssetID, error) {
	if _, _, err := e.Decode(); err != nil {
		return 0, err
	}
	if uint64(e) > math.MaxUint64-uint64(OutcomeAssetOffset) {
		return 0, ErrOutcomeIdentifierOverflow
	}
	return AssetID(e) + OutcomeAssetOffset, nil
}

// DecodeOutcomeCoin decodes a canonical HIP-4 coin name.
func DecodeOutcomeCoin(coin Coin) (OutcomeID, SideIndex, error) {
	return decodeOutcomeName(string(coin), '#')
}

// DecodeOutcomeToken decodes a canonical HIP-4 token name.
func DecodeOutcomeToken(token OutcomeToken) (OutcomeID, SideIndex, error) {
	return decodeOutcomeName(string(token), '+')
}

// DecodeOutcomeAsset applies the inverse HIP-4 formula to an asset ID that
// the caller obtained in an outcome context. A numeric match cannot establish
// namespace membership, market existence, or network identity.
func DecodeOutcomeAsset(asset AssetID) (OutcomeID, SideIndex, error) {
	if asset < OutcomeAssetOffset {
		return 0, 0, ErrOutcomeIdentifierNamespace
	}
	return OutcomeEncoding(asset - OutcomeAssetOffset).Decode()
}

func decodeOutcomeName(name string, prefix byte) (OutcomeID, SideIndex, error) {
	if len(name) == 0 || name[0] != prefix {
		return 0, 0, ErrOutcomeIdentifierPrefix
	}
	digits := name[1:]
	if !isDecimalDigits(digits) || (len(digits) > 1 && digits[0] == '0') {
		return 0, 0, ErrInvalidOutcomeEncoding
	}
	number, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return 0, 0, ErrOutcomeIdentifierOverflow
	}
	return OutcomeEncoding(number).Decode()
}
