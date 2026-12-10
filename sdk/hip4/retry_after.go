package hip4

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxRetryAfterDuration = time.Duration(1<<63 - 1)

var (
	ErrInvalidRetryAfter = errors.New(
		"invalid Retry-After header",
	)

	ErrRetryAfterTooLong = errors.New(
		"Retry-After exceeds permitted waiting period",
	)
)

// parseRetryAfter parses the two standard HTTP
// Retry-After formats:
//
//   - Non-negative integer delay in seconds.
//   - HTTP-date.
//
// The boolean indicates whether a header value
// was present.
//
// Values that exceed time.Duration's representable
// range are rejected rather than silently truncated.
func parseRetryAfter(
	value string,
	now time.Time,
) (time.Duration, bool, error) {
	value = strings.Trim(value, " \t")

	if value == "" {
		return 0, false, nil
	}

	if isDecimalDigits(value) {
		// Remove leading zeros before parsing.
		// A long sequence of zeros is still valid.
		digits := strings.TrimLeft(value, "0")

		if digits == "" {
			return 0, true, nil
		}

		seconds, err := strconv.ParseUint(
			digits,
			10,
			64,
		)
		if err != nil {
			return 0, true, ErrRetryAfterTooLong
		}

		maxSeconds := uint64(
			maxRetryAfterDuration / time.Second,
		)

		if seconds > maxSeconds {
			return 0, true, ErrRetryAfterTooLong
		}

		return time.Duration(seconds) *
			time.Second, true, nil
	}

	retryTime, err := http.ParseTime(value)
	if err != nil {
		return 0, true, ErrInvalidRetryAfter
	}

	if !retryTime.After(now) {
		return 0, true, nil
	}

	// time.Time.Sub saturates when the difference
	// cannot fit inside a time.Duration.
	// Check the representable boundary first.
	if retryTime.After(
		now.Add(maxRetryAfterDuration),
	) {
		return 0, true, ErrRetryAfterTooLong
	}

	return retryTime.Sub(now), true, nil
}

func isDecimalDigits(value string) bool {
	if value == "" {
		return false
	}

	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}

	return true
}
