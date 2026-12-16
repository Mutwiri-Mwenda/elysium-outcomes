package hip4

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxRetryAfterDuration = time.Duration(1<<63 - 1)

var (
	// ErrInvalidRetryAfter identifies malformed throttle delay metadata.
	ErrInvalidRetryAfter = errors.New(
		"invalid Retry-After header",
	)

	// ErrRetryAfterTooLong identifies a Retry-After duration beyond representable waiting bounds.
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

// retryAfterMetadata preserves all field lines without changing HTTPError's
// public shape or the rendered error.
type retryAfterMetadata struct {
	httpErr   *HTTPError
	values    []string
	deadline  time.Time
	malformed bool
	overflow  bool
}

func (e *retryAfterMetadata) Error() string { return e.httpErr.Error() }
func (e *retryAfterMetadata) Unwrap() error { return e.httpErr }

func withRetryAfterMetadata(httpErr *HTTPError, values []string, completed time.Time) error {
	if len(values) < 2 && numericRetryAfterList(httpErr.RetryAfter) == nil {
		return httpErr
	}

	metadata := &retryAfterMetadata{httpErr: httpErr, values: slices.Clone(values)}
	var empty, nonEmpty bool
	for _, value := range metadata.values {
		delay, present, err := parseRetryAfter(value, completed)
		if !present {
			empty = true
			continue
		}
		nonEmpty = true
		if errors.Is(err, ErrInvalidRetryAfter) {
			if parts := numericRetryAfterList(value); parts != nil {
				for _, part := range parts {
					delay, _, err := parseRetryAfter(part, completed)
					metadata.addDelay(completed, delay, err)
				}
				continue
			}
		}
		metadata.addDelay(completed, delay, err)
	}
	metadata.malformed = metadata.malformed || (empty && nonEmpty)
	return metadata
}

func (e *retryAfterMetadata) addDelay(completed time.Time, delay time.Duration, err error) {
	switch err {
	case ErrRetryAfterTooLong:
		e.overflow = true
	case ErrInvalidRetryAfter:
		e.malformed = true
	case nil:
		if deadline := completed.Add(delay); deadline.After(e.deadline) {
			e.deadline = deadline
		}
	}
}

// Only recover combined fields made entirely of decimal delays. A whole
// HTTP-date is parsed separately, and combined dates or mixed lists are
// treated as malformed.
func numericRetryAfterList(value string) []string {
	if !strings.Contains(value, ",") {
		return nil
	}
	parts := strings.Split(value, ",")
	for _, part := range parts {
		if !isDecimalDigits(strings.Trim(part, " \t")) {
			return nil
		}
	}
	return parts
}

func retryAfterDelay(failure error, httpErr *HTTPError, now time.Time) (delay time.Duration, malformed bool, err error) {
	var metadata *retryAfterMetadata
	if errors.As(failure, &metadata) && metadata.httpErr == httpErr {
		if metadata.overflow {
			return 0, metadata.malformed, ErrRetryAfterTooLong
		}
		if metadata.deadline.After(now) {
			delay = metadata.deadline.Sub(now)
		}
		return delay, metadata.malformed, nil
	}

	delay, _, err = parseRetryAfter(httpErr.RetryAfter, now)
	if errors.Is(err, ErrInvalidRetryAfter) {
		return 0, true, nil
	}
	return delay, false, err
}
