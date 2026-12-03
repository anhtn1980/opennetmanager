package migrate

import "strings"

// statements splits SQL at top-level semicolons and drops comments. It knows
// quoted strings (also with the E prefix), quoted identifiers, dollar quoting
// and nested block comments, which is enough to count statements; PostgreSQL
// remains the judge of whether they are valid.
func statements(sql string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(sql); {
		rest := sql[i:]
		switch c := sql[i]; {
		case strings.HasPrefix(rest, "--"):
			n := strings.IndexByte(rest, '\n')
			if n < 0 {
				n = len(rest)
			}
			cur.WriteByte(' ')
			i += n
		case strings.HasPrefix(rest, "/*"):
			cur.WriteByte(' ')
			i += blockComment(rest)
		case c == '\'' || c == '"':
			escapes := c == '\'' && i > 0 && (sql[i-1] == 'e' || sql[i-1] == 'E') && (i == 1 || !identByte(sql[i-2]))
			n := quoted(rest, escapes)
			cur.WriteString(rest[:n])
			i += n
		case c == '$' && (i == 0 || !identByte(sql[i-1])) && dollarTag(rest) != "":
			tag := dollarTag(rest)
			n := len(rest)
			if end := strings.Index(rest[len(tag):], tag); end >= 0 {
				n = end + 2*len(tag)
			}
			cur.WriteString(rest[:n])
			i += n
		case c == ';':
			flush()
			i++
		default:
			cur.WriteByte(c)
			i++
		}
	}
	flush()
	return out
}

// blockComment returns the length of the comment at the start of s.
func blockComment(s string) int {
	depth := 0
	for i := 0; i+1 < len(s); i++ {
		switch s[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

// quoted returns the length of the quoted token at the start of s.
func quoted(s string, backslashEscapes bool) int {
	q := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case backslashEscapes && s[i] == '\\':
			i++
		case s[i] == q:
			if i+1 < len(s) && s[i+1] == q {
				i++
				continue
			}
			return i + 1
		}
	}
	return len(s)
}

// dollarTag returns the opening tag ("$$" or "$name$") at the start of s, or "".
func dollarTag(s string) string {
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '$':
			return s[:i+1]
		case !identByte(c) || (i == 1 && c >= '0' && c <= '9'):
			return ""
		}
	}
	return ""
}

func identByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
