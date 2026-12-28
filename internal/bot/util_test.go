package bot

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"10", 10 * time.Minute, true},
		{"30s", 30 * time.Second, true},
		{"5m", 5 * time.Minute, true},
		{"1h30m", 90 * time.Minute, true},
		{"7d", 7 * 24 * time.Hour, true},
		{"2w", 14 * 24 * time.Hour, true},
		{"1mo", 30 * 24 * time.Hour, true},
		{"1y", 365 * 24 * time.Hour, true},
		{"0", 0, true},
		{"", 0, false},
		{"abc", 0, false},
		{"1x", 0, false},
		{"-5m", 0, false},
		{"h", 0, false},
	}
	for _, tc := range tests {
		got, err := parseDuration(tc.in)
		if tc.ok {
			if err != nil {
				t.Errorf("parseDuration(%q) error: %v", tc.in, err)
				continue
			}
			if got != tc.want {
				t.Errorf("parseDuration(%q) = %v, want %v", tc.in, got, tc.want)
			}
		} else if err == nil {
			t.Errorf("parseDuration(%q) = %v, want error", tc.in, got)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		0:                               "0s",
		45 * time.Second:                "45s",
		10 * time.Minute:                "10m",
		90 * time.Minute:                "1h30m",
		25 * time.Hour:                  "1d1h",
		7 * 24 * time.Hour:              "7d",
		30*24*time.Hour + 5*time.Minute: "30d5m",
	}
	for d, want := range cases {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestSplitArgsAndUserArg(t *testing.T) {
	args := splitArgs(`ban <@123> 1h "being very rude" -ddays 2`)
	want := []string{"ban", "<@123>", "1h", "being very rude", "-ddays", "2"}
	if len(args) != len(want) {
		t.Fatalf("splitArgs = %#v, want %#v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("splitArgs[%d] = %q, want %q", i, args[i], want[i])
		}
	}

	for _, in := range []string{"<@123>", "<@!123>", "123", " <@104857600123> "} {
		id, ok := parseUserArg(in)
		if !ok {
			t.Errorf("parseUserArg(%q) failed", in)
		}
		if len(id) == 0 {
			t.Errorf("parseUserArg(%q) returned empty ID", in)
		}
	}
	for _, in := range []string{"", "abc", "<@&123>", "<@>", "<@12a>"} {
		if _, ok := parseUserArg(in); ok {
			t.Errorf("parseUserArg(%q) should fail", in)
		}
	}
	if id, ok := parseRoleArg("<@&77>"); !ok || id != "77" {
		t.Errorf("parseRoleArg = %q, %v", id, ok)
	}
	if id, ok := parseChannelArg("<#55>"); !ok || id != "55" {
		t.Errorf("parseChannelArg = %q, %v", id, ok)
	}
}

func TestSpamTracker(t *testing.T) {
	s := newSpamTracker()
	now := time.Now()
	key := spamKey(1, 2, 3)
	s.Record(key, "Hello", now)
	s.Record(key, "hello ", now.Add(time.Second))
	s.Record(key, "HELLO", now.Add(2*time.Second))
	if !s.IsSpam(key, "hello", 3, 30*time.Second, now.Add(2*time.Second)) {
		t.Error("three identical messages should be spam")
	}
	if s.IsSpam(key, "hello", 4, 30*time.Second, now.Add(2*time.Second)) {
		t.Error("only three messages were sent; count 4 must not match")
	}
	// Outside the time window.
	if s.IsSpam(key, "hello", 3, 5*time.Second, now.Add(10*time.Second)) {
		t.Error("messages outside the window must not count")
	}
	// A different message breaks the run.
	s.Record(key, "something else", now.Add(3*time.Second))
	s.Record(key, "hello", now.Add(4*time.Second))
	s.Record(key, "hello", now.Add(5*time.Second))
	if s.IsSpam(key, "hello", 3, 30*time.Second, now.Add(5*time.Second)) {
		t.Error("different message between repeats must reset the run")
	}
	// Empty content is never spam.
	if s.IsSpam(spamKey(1, 2, 9), "", 2, time.Minute, now) {
		t.Error("empty content must not be spam")
	}
}
