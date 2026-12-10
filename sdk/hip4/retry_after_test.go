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
