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
	// An unencoded password may contain any character, including "/", "@",
	// spaces and quotes. Fail closed: redact up to the last "@" of the line.
	urlPassword = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@"'\[\]?#]*:).*@`)
	// SNMP community quoted in prose: community "x", community string 'x'.
	quotedCommunity = regexp.MustCompile(`(?i)(community(?:[ \t]+string)?[ \t]+)(?:(")(?:\\.|[^"\\\n])*"?|(')[^'\n]*'?)`)
	// A key containing a stem, then ":" or "=", allowing (escaped) quotes.
	// IsSensitiveKey has the final say on the key.
	assignment = regexp.MustCompile(`(?i)([a-z0-9_.\-]*(?:pass|pwd|psk|community|(?:auth|priv|private|pre[_\-]?shared|master|api|hmac|signing)[_\-]?key|token|secret|authorization|cookie|onm_session)[a-z0-9_.\-]*)(?:\\*["'])?[ \t]*(?::=|=>|[:=])[ \t]*`)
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
	s = quotedCommunity.ReplaceAllString(s, "${1}${2}${3}"+Placeholder+"${2}${3}")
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
		// "&" ends a value only in a query string; elsewhere (libpq DSNs) it
		// is an ordinary password character.
		query := m[0] > 0 && (s[m[0]-1] == '?' || s[m[0]-1] == '&')
		start, end := valueSpan(s, m[1], key, query)
		// Skip only a value that is exactly the placeholder (whose closing
		// bracket valueSpan may have trimmed).
		if start == end || strings.HasPrefix(s[start:], Placeholder) && end-start <= len(Placeholder) {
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

// valueSpan locates the value of key that starts at i.
func valueSpan(s string, i int, key string, query bool) (int, int) {
	q := i
	for q < len(s) && s[q] == '\\' {
		q++
	}
	if q < len(s) && (s[q] == '"' || s[q] == '\'') {
		// depth backslashes precede the opening quote (JSON nested in a
		// string). The closing quote has as many, plus any pairs of literal
		// backslashes at that depth; other runs are quotes inside the value.
		quote, depth, run := s[q], q-i, 0
		for j := q + 1; j < len(s); j++ {
			if s[j] == quote && run%(2*(depth+1)) == depth {
				return q + 1, j - depth
			}
			if s[j] == '\\' {
				run++
			} else {
				run = 0
			}
		}
		return q + 1, len(s)
	}
	// Header-like values and passphrases may contain spaces: take the line.
	stop := " \t\r\n"
	if query {
		stop += "&"
	}
	name := normalize(key)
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
