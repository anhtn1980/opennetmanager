package redact

import (
	"regexp"
	"strings"
)

var (
	// An unterminated block is redacted to the end of the string.
	pemKey = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY[A-Z0-9 ]*-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY[A-Z0-9 ]*-----|\z)`)
	// API tokens (SEC-006). Display prefixes ("onm_" + 8) are shorter.
	apiToken    = regexp.MustCompile(`onm_[A-Za-z0-9_\-]{20,}`)
	credentials = regexp.MustCompile(`(?i)\b(bearer[ \t]+)[A-Za-z0-9._~+/=\-]{8,}|\b(basic[ \t]+)[A-Za-z0-9+/=]{16,}`)
	urlPassword = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@"']*:)[^\s/"']+@`)
	// A key containing a stem, then ":" or "=", allowing (escaped) quotes.
	assignment = regexp.MustCompile(`(?i)([a-z0-9_.\-]*(?:pass(?:word|wd|phrase)|(?:auth|priv)[_.\-]?pass|community|(?:auth|priv|private|preshared|pre_shared|master|api)[_\-]?key|token|secret|authorization|cookie|onm_session|pwd|psk)[a-z0-9_.\-]*)(?:\\*["'])?[ \t]*(?::=|=>|[:=])[ \t]*`)
)

// String applies the pattern-based rules to free text.
func String(s string) string {
	s = pemKey.ReplaceAllString(s, Placeholder)
	s = apiToken.ReplaceAllStringFunc(s, func(m string) string {
		// Real tokens are random base64url; lower-case snake_case names such
		// as metric names ("onm_audit_chain_status") are kept.
		if strings.ContainsAny(m[4:], "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			return Placeholder
		}
		return m
	})
	s = credentials.ReplaceAllString(s, "${1}${2}"+Placeholder)
	s = urlPassword.ReplaceAllString(s, "${1}"+Placeholder+"@")
	return assignments(s)
}

// assignments redacts the value of every sensitive "key=value" pair in s.
func assignments(s string) string {
	var b strings.Builder
	done := 0
	for _, m := range assignment.FindAllStringSubmatchIndex(s, -1) {
		key := s[m[2]:m[3]]
		// ".go" keys are file:line positions in stack traces.
		if m[0] < done || strings.HasSuffix(key, ".go") || !IsSensitiveKey(key) {
			continue
		}
		start, end := valueSpan(s, m[1], strings.ToLower(key))
		if start == end || strings.HasPrefix(s[start:], Placeholder) {
			continue
		}
		b.WriteString(s[done:start])
		b.WriteString(Placeholder)
		done = end
	}
	if done == 0 {
		return s
	}
	b.WriteString(s[done:])
	return b.String()
}

// valueSpan locates the value that starts at i.
func valueSpan(s string, i int, key string) (int, int) {
	q := i
	for q < len(s) && s[q] == '\\' {
		q++
	}
	if q < len(s) && (s[q] == '"' || s[q] == '\'') {
		quote, escaped := s[q], q > i
		for j := q + 1; j < len(s); j++ {
			switch {
			case s[j] == quote && !escaped:
				return q + 1, j
			case s[j] == '\\' && escaped && j+1 < len(s) && s[j+1] == quote:
				return q + 1, j
			case s[j] == '\\' && !escaped:
				j++
			}
		}
		return q + 1, len(s)
	}
	// Header-like values and passphrases may contain spaces: take the line.
	stop := " \t\r\n&"
	name := separators.Replace(key)
	for _, whole := range []string{"authorization", "cookie", "passphrase", "authpass", "privpass"} {
		if strings.Contains(name, whole) {
			stop = "\r\n"
		}
	}
	end := len(s)
	if n := strings.IndexAny(s[i:], stop); n >= 0 {
		end = i + n
	}
	// Leave closing punctuation of the surrounding text in place.
	return i, i + len(strings.TrimRight(s[i:end], `,;.:)]}>"'`))
}
