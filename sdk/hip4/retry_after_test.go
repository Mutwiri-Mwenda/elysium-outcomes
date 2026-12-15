package hip4

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseRetryAfterSeconds(t *testing.T) {
	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 0, time.UTC,
	)

	tests := []struct {
		name        string
		value       string
		want        time.Duration
		wantPresent bool
	}{
		{
			name:  "missing header",
			value: "",
		},
		{
			name:  "whitespace only",
			value: " \t ",
		},
		{
			name:        "zero seconds",
			value:       "0",
			wantPresent: true,
		},
		{
			name:        "one second",
			value:       "1",
			want:        time.Second,
			wantPresent: true,
		},
		{
			name:        "thirty seconds",
			value:       "30",
			want:        30 * time.Second,
			wantPresent: true,
		},
		{
			name:        "leading zeros",
			value:       "00030",
			want:        30 * time.Second,
			wantPresent: true,
		},
		{
			name:        "surrounding whitespace",
			value:       " \t30\t ",
			want:        30 * time.Second,
			wantPresent: true,
		},
		{
			name:        "many leading zeros",
			value:       strings.Repeat("0", 100) + "5",
			want:        5 * time.Second,
			wantPresent: true,
		},
		{
			name:        "many zeros",
			value:       strings.Repeat("0", 100),
			wantPresent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, present, err := parseRetryAfter(
				tt.value,
				now,
			)

			if err != nil {
				t.Fatal(err)
			}

			if present != tt.wantPresent {
				t.Fatalf(
					"present = %v, want %v",
					present,
					tt.wantPresent,
				)
			}

			if got != tt.want {
				t.Fatalf(
					"delay = %s, want %s",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestParseRetryAfterHTTPDate(t *testing.T) {
	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 0, time.UTC,
	)

	tests := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{
			name: "future date",
			value: now.Add(30 * time.Second).
				Format(http.TimeFormat),
			want: 30 * time.Second,
		},
		{
			name: "current date",
			value: now.Format(
				http.TimeFormat,
			),
			want: 0,
		},
		{
			name: "past date",
			value: now.Add(-time.Minute).
				Format(http.TimeFormat),
			want: 0,
		},
		{
			name: "RFC850 legacy format",
			value: now.Add(time.Minute).
				Format(time.RFC850),
			want: time.Minute,
		},
		{
			name: "ANSI C legacy format",
			value: now.Add(time.Minute).
				Format(time.ANSIC),
			want: time.Minute,
		},
		{
			name: "date with surrounding whitespace",
			value: " \t" +
				now.Add(time.Minute).
					Format(http.TimeFormat) +
				" ",
			want: time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, present, err := parseRetryAfter(
				tt.value,
				now,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !present {
				t.Fatal("header should be present")
			}

			if got != tt.want {
				t.Fatalf(
					"delay = %s, want %s",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestParseRetryAfterFractionalClock(t *testing.T) {
	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 500000000, time.UTC,
	)

	value := "Fri, 11 Dec 2026 12:00:02 GMT"

	got, present, err := parseRetryAfter(
		value,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !present {
		t.Fatal("header should be present")
	}

	if got != 1500*time.Millisecond {
		t.Fatalf("unexpected delay: %s", got)
	}
}

func TestParseRetryAfterMalformed(t *testing.T) {
	now := time.Now()

	tests := []string{
		"-1",
		"+1",
		"1.5",
		"1e3",
		"NaN",
		"Infinity",
		"30 seconds",
		"1 2",
		"1, 2",
		"invalid date",
		"2026-12-11T12:00:00Z",
		"Fri, 99 Dec 2026 12:00:00 GMT",
		"１２",
		"\n30",
		"30\r\n",
	}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			got, present, err := parseRetryAfter(
				value,
				now,
			)

			if !errors.Is(
				err,
				ErrInvalidRetryAfter,
			) {
				t.Fatalf(
					"expected invalid header error, got %v",
					err,
				)
			}

			if !present {
				t.Fatal("malformed header is present")
			}

			if got != 0 {
				t.Fatal("invalid header returned delay")
			}
		})
	}
}

func TestParseRetryAfterMaximumSeconds(t *testing.T) {
	maxSeconds := uint64(
		maxRetryAfterDuration / time.Second,
	)

	value := strconv.FormatUint(
		maxSeconds,
		10,
	)

	got, present, err := parseRetryAfter(
		value,
		time.Now(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if !present {
		t.Fatal("header should be present")
	}

	want := time.Duration(maxSeconds) *
		time.Second

	if got != want {
		t.Fatalf(
			"delay = %s, want %s",
			got,
			want,
		)
	}
}

func TestParseRetryAfterOverflow(t *testing.T) {
	maxSeconds := uint64(
		maxRetryAfterDuration / time.Second,
	)

	tests := []string{
		strconv.FormatUint(maxSeconds+1, 10),
		"18446744073709551615",
		"18446744073709551616",
		strings.Repeat("9", 1000),
	}

	for _, value := range tests {
		got, present, err := parseRetryAfter(
			value,
			time.Now(),
		)

		if !errors.Is(err, ErrRetryAfterTooLong) {
			t.Fatalf(
				"expected overflow protection, got %v",
				err,
			)
		}

		if !present {
			t.Fatal("header should be present")
		}

		if got != 0 {
			t.Fatal("overflow returned a delay")
		}
	}
}

func TestParseRetryAfterDateOverflow(t *testing.T) {
	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 0, time.UTC,
	)

	future := time.Date(
		9999, time.December, 31,
		12, 0, 0, 0, time.UTC,
	)

	got, present, err := parseRetryAfter(
		future.Format(http.TimeFormat),
		now,
	)

	if !errors.Is(err, ErrRetryAfterTooLong) {
		t.Fatalf(
			"expected date overflow error, got %v",
			err,
		)
	}

	if !present {
		t.Fatal("header should be present")
	}

	if got != 0 {
		t.Fatal("overflow returned a delay")
	}
}

func TestIsDecimalDigits(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", false},
		{"0", true},
		{"1234567890", true},
		{"0001", true},
		{"-1", false},
		{"+1", false},
		{"1.0", false},
		{"1 2", false},
		{"abc", false},
		{"１２", false},
	}

	for _, tt := range tests {
		if got := isDecimalDigits(tt.value); got != tt.want {
			t.Errorf(
				"isDecimalDigits(%q) = %v, want %v",
				tt.value,
				got,
				tt.want,
			)
		}
	}
}

func FuzzParseRetryAfter(f *testing.F) {
	f.Add("")
	f.Add("0")
	f.Add("30")
	f.Add("-1")
	f.Add("1.5")
	f.Add("18446744073709551616")
	f.Add("Fri, 11 Dec 2026 12:00:30 GMT")

	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 0, time.UTC,
	)

	f.Fuzz(func(t *testing.T, value string) {
		delay, present, err := parseRetryAfter(
			value,
			now,
		)

		if delay < 0 {
			t.Fatal("negative retry delay")
		}

		if !present {
			if delay != 0 || err != nil {
				t.Fatal("invalid absent-header result")
			}

			if strings.Trim(value, " \t") != "" {
				t.Fatal("nonempty header marked absent")
			}

			return
		}

		if err != nil {
			if delay != 0 {
				t.Fatal("failed parse returned delay")
			}

			if !errors.Is(err, ErrInvalidRetryAfter) &&
				!errors.Is(err, ErrRetryAfterTooLong) {
				t.Fatalf(
					"unexpected error type: %v",
					err,
				)
			}
		}

		secondDelay, secondPresent, secondErr :=
			parseRetryAfter(value, now)

		if delay != secondDelay ||
			present != secondPresent ||
			err != secondErr {
			t.Fatal("parser is not deterministic")
		}
	})
}

func TestRetryAfterNormalizationPermutations(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	date := now.Add(20 * time.Second)
	past := now.Add(-time.Minute).Format(http.TimeFormat)
	maxSeconds := int64(maxRetryAfterDuration / time.Second)
	maxDelay := time.Duration(maxSeconds) * time.Second
	for _, tt := range []struct {
		name      string
		values    []string
		delay     time.Duration
		malformed bool
		overflow  bool
	}{
		{"identical", []string{"9", "9"}, 9 * time.Second, false, false},
		{"numeric", []string{"1", "9", "5"}, 9 * time.Second, false, false},
		{"dates", []string{past, date.Format(http.TimeFormat)}, 20 * time.Second, false, false},
		{"three date formats", []string{date.Format(http.TimeFormat), date.Format(time.RFC850), date.Format(time.ANSIC)}, 20 * time.Second, false, false},
		{"mixed dates and numbers", []string{"21", date.Format(http.TimeFormat), "5"}, 21 * time.Second, false, false},
		{"numeric list", []string{"1, 22 ,\t3", "9"}, 22 * time.Second, false, false},
		{"combined dates", []string{date.Format(http.TimeFormat) + ", " + past, "9"}, 9 * time.Second, true, false},
		{"mixed combined field", []string{date.Format(http.TimeFormat) + ", 300", "9"}, 9 * time.Second, true, false},
		{"partially malformed list", []string{"300, invalid", "9"}, 9 * time.Second, true, false},
		{"invalid duplicates", []string{"invalid", "300"}, 300 * time.Second, true, false},
		{"empty and valid", []string{"\t", "9"}, 9 * time.Second, true, false},
		{"all empty", []string{"", " \t"}, 0, false, false},
		{"all malformed", []string{"invalid", "1, "}, 0, true, false},
		{"past date", []string{past, past}, 0, false, false},
		{"maximum numeric", []string{strconv.FormatInt(maxSeconds, 10), "9"}, maxDelay, false, false},
		{"numeric boundary overflow", []string{strconv.FormatInt(maxSeconds+1, 10), "9"}, 0, false, true},
		{"maximum whole-second date", []string{now.Add(maxDelay).Format(http.TimeFormat), "9"}, maxDelay, false, false},
		{"date boundary overflow", []string{now.Add(maxDelay + maxRetryAfterDuration%time.Second).Add(time.Second).Format(http.TimeFormat), "9"}, 0, false, true},
		{"overflow", []string{"99999999999999999999999", "9", "invalid"}, 0, true, true},
		{"combined overflow", []string{"9, 99999999999999999999999", "3"}, 0, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var permute func(int)
			permute = func(i int) {
				if i < len(tt.values) {
					for j := i; j < len(tt.values); j++ {
						tt.values[i], tt.values[j] = tt.values[j], tt.values[i]
						permute(i + 1)
						tt.values[i], tt.values[j] = tt.values[j], tt.values[i]
					}
					return
				}
				httpErr := &HTTPError{StatusCode: http.StatusTooManyRequests, RetryAfter: tt.values[0]}
				failure := withRetryAfterMetadata(httpErr, tt.values, now)
				delay, malformed, err := retryAfterDelay(failure, httpErr, now)
				if delay != tt.delay || malformed != tt.malformed ||
					(tt.overflow && !errors.Is(err, ErrRetryAfterTooLong)) ||
					(!tt.overflow && err != nil) {
					t.Fatalf("%q: delay=%v malformed=%v error=%v", tt.values, delay, malformed, err)
				}
				if !tt.overflow && tt.delay > time.Second {
					later, _, err := retryAfterDelay(failure, httpErr, now.Add(time.Second))
					if later != tt.delay-time.Second || err != nil {
						t.Fatalf("%q: later delay=%v, error=%v", tt.values, later, err)
					}
				}
			}
			permute(0)
		})
	}
}
