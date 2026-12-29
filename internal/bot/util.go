package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/nebuff/mooted-go"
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
	return errors.As(err, &ae) && ae.IsNotFound()
}

// optionalString returns Some(v) when v is not empty, so an empty value stays omitted.
func optionalString(v string) mooted.Optional[string] {
	if v == "" {
		return mooted.Optional[string]{}
	}
	return mooted.Some(v)
}

func (b *Bot) ctx() context.Context {
	if b.runCtx != nil {
		return b.runCtx
	}
	return context.Background()
}

// ---------------------------------------------------------------------------
// Helpers for the mooted-go interaction types

func interactionCommunityID(in *mooted.Interaction) int64 {
	if in == nil || in.CommunityID == nil {
		return 0
	}
	return *in.CommunityID
}

// valueText turns one JSON option, field or value into text.
func valueText(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
	case string:
		return x, true
	case bool:
		return strconv.FormatBool(x), true
	case json.Number:
		return x.String(), true
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	default:
		return "", false
	}
}

// fieldText turns a modal field value into text. A list returns its first item.
func fieldText(v any) string {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if s := fieldText(item); s != "" {
				return s
			}
		}
		return ""
	case []string:
		for _, item := range x {
			if s := strings.TrimSpace(item); s != "" {
				return s
			}
		}
		return ""
	case map[string]any:
		return ""
	default:
		s, ok := valueText(v)
		if !ok {
			return ""
		}
		return s
	}
}

func interactionFieldString(in *mooted.Interaction, name string) string {
	if in == nil {
		return ""
	}
	raw, ok := in.Fields[name]
	if !ok {
		return ""
	}
	return fieldText(raw)
}

func interactionFieldIDs(in *mooted.Interaction, name string) []int64 {
	if in == nil {
		return nil
	}
	raw, ok := in.Fields[name]
	if !ok || raw == nil {
		return nil
	}
	items := []any{raw}
	if list, ok := raw.([]any); ok {
		items = list
	}
	var out []int64
	for _, item := range items {
		s, ok := valueText(item)
		if !ok {
			continue
		}
		s = strings.TrimSpace(s)
		if id, err := strconv.ParseInt(s, 10, 64); err == nil && id != 0 {
			out = append(out, id)
		}
	}
	return out
}

func interactionFieldID(in *mooted.Interaction, name string) (int64, bool) {
	ids := interactionFieldIDs(in, name)
	if len(ids) == 0 {
		return 0, false
	}
	return ids[0], true
}

func interactionFieldBool(in *mooted.Interaction, name string) (bool, bool) {
	if in == nil {
		return false, false
	}
	raw, ok := in.Fields[name]
	if !ok {
		return false, false
	}
	if raw == nil {
		return false, true
	}
	s, ok := valueText(raw)
	if !ok {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "on":
		return true, true
	case "false", "0", "off", "null", "":
		return false, true
	}
	return false, false
}

func interactionValue(in *mooted.Interaction, i int) string {
	if in == nil || i < 0 || i >= len(in.Values) {
		return ""
	}
	s, _ := valueText(in.Values[i])
	return s
}
