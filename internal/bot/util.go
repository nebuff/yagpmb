package bot

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"yagpmb/internal/mooted"
)

var errBadUserArg = errors.New("not a user mention or user ID")

func int64String(n int64) string { return strconv.FormatInt(n, 10) }

func nowUnix() int64 { return time.Now().Unix() }

func mentionUser(id int64) string    { return "<@" + int64String(id) + ">" }
func mentionChannel(id int64) string { return "<#" + int64String(id) + ">" }
func mentionRole(id int64) string    { return "<@&" + int64String(id) + ">" }

// parseDuration mirrors YAGPDB's duration syntax: 1h30m, 7d, 2w, 1mo, 1y, 30s.
// A number without a unit means minutes (so "10" is ten minutes).
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty duration")
	}
	var (
		total      time.Duration
		numBuf     string
		modBuf     string
		components int
	)
	flush := func() error {
		if numBuf == "" && modBuf == "" {
			return nil
		}
		if numBuf == "" {
			return fmt.Errorf("missing number before %q", modBuf)
		}
		n, err := strconv.ParseInt(numBuf, 10, 64)
		if err != nil || n < 0 {
			return fmt.Errorf("invalid duration %q", s)
		}
		var unit time.Duration
		switch {
		case strings.HasPrefix(modBuf, "s"):
			unit = time.Second
		case modBuf == "" || (strings.HasPrefix(modBuf, "m") && (len(modBuf) < 2 || modBuf[1] != 'o')):
			unit = time.Minute
		case strings.HasPrefix(modBuf, "h"):
			unit = time.Hour
		case strings.HasPrefix(modBuf, "d"):
			unit = 24 * time.Hour
		case strings.HasPrefix(modBuf, "w"):
			unit = 7 * 24 * time.Hour
		case strings.HasPrefix(modBuf, "mo"):
			unit = 30 * 24 * time.Hour
		case strings.HasPrefix(modBuf, "y"):
			unit = 365 * 24 * time.Hour
		default:
			return fmt.Errorf("unknown duration unit %q", modBuf)
		}
		if n > 0 && n > math.MaxInt64/int64(unit) {
			return errors.New("duration is too long")
		}
		d := time.Duration(n) * unit
		if d > 0 && total > math.MaxInt64-d {
			return errors.New("duration is too long")
		}
		total += d
		components++
		numBuf, modBuf = "", ""
		return nil
	}
	for _, r := range s {
		switch {
		case unicode.IsDigit(r):
			if modBuf != "" {
				if err := flush(); err != nil {
					return 0, err
				}
			}
			numBuf += string(r)
		case unicode.IsSpace(r):
			continue
		case r == '-':
			return 0, fmt.Errorf("invalid duration %q", s)
		default:
			modBuf += string(r)
		}
	}
	if err := flush(); err != nil {
		return 0, err
	}
	if components == 0 {
		return 0, fmt.Errorf("invalid duration %q", s)
	}
	return total, nil
}

// formatDuration turns a duration into a short readable string such as 1d2h30m.
func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	total := int64(d / time.Second)
	days := total / 86400
	total %= 86400
	hours := total / 3600
	total %= 3600
	mins := total / 60
	secs := total % 60
	var sb strings.Builder
	if days > 0 {
		fmt.Fprintf(&sb, "%dd", days)
	}
	if hours > 0 {
		fmt.Fprintf(&sb, "%dh", hours)
	}
	if mins > 0 {
		fmt.Fprintf(&sb, "%dm", mins)
	}
	if secs > 0 {
		fmt.Fprintf(&sb, "%ds", secs)
	}
	return sb.String()
}

// parseUserArg accepts <@123>, <@!123>, or 123 and returns the numeric string.
func parseUserArg(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<@") && strings.HasSuffix(s, ">") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "<@"), ">")
		s = strings.TrimPrefix(s, "!")
	}
	if s == "" || len(s) > 20 {
		return "", false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return s, true
}

// parseRoleArg accepts <@&123> or 123 and returns the numeric string.
func parseRoleArg(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<@&") && strings.HasSuffix(s, ">") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "<@&"), ">")
	}
	if s == "" || len(s) > 20 {
		return "", false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return s, true
}

// parseChannelArg accepts <#123> or 123 and returns the numeric string.
func parseChannelArg(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<#") && strings.HasSuffix(s, ">") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "<#"), ">")
	}
	if s == "" || len(s) > 20 {
		return "", false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return s, true
}

// splitArgs splits a command line into arguments, honoring single and double quotes.
func splitArgs(s string) []string {
	var (
		args    []string
		cur     strings.Builder
		quote   rune
		started bool
		escaped bool
	)
	flush := func() {
		if started {
			args = append(args, cur.String())
			cur.Reset()
			started = false
		}
	}
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			started = true
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
			started = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			started = true
		case unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if escaped {
		cur.WriteRune('\\')
	}
	flush()
	return args
}

// splitFirstField trims leading spaces and splits off the first whitespace-delimited word.
func splitFirstField(s string) (first, rest string) {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	for i, r := range s {
		if unicode.IsSpace(r) {
			return s[:i], strings.TrimLeftFunc(s[i:], unicode.IsSpace)
		}
	}
	return s, ""
}

// parseMootedTime parses the timestamp formats Mooted uses.
func parseMootedTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// truncate shortens s to at most max runes, adding an ellipsis when cut.
func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

// apiErrorText returns a short user-facing error message for a Mooted call.
func apiErrorText(err error) string {
	if err == nil {
		return ""
	}
	var ae *mooted.APIError
	if errors.As(err, &ae) {
		return ae.UserMessage()
	}
	return err.Error()
}

// isNotFound reports whether err is a Mooted 404.
func isNotFound(err error) bool {
	var ae *mooted.APIError
	return errors.As(err, &ae) && ae.Status == 404
}
