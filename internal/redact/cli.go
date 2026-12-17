package redact

import (
	"regexp"
	"strings"
)

// A value after a CLI keyword or flag: a single- or double-quoted string (to
// its closing quote, or to the end of the line), or a word that does not start
// with "-" (the next flag).
const cliValue = `(?:'[^'\n]*'?|"(?:\\.|[^"\\\n])*"?|[^\s'"-][^\s]*)`

// Device CLI syntax that carries a credential. It fails closed: an ordinary
// word after "password" or "secret" is redacted too.
var cliSecret = []*regexp.Regexp{
	// snmp-server community x, snmp-server user u g v3 auth sha x priv aes y
	regexp.MustCompile(`(?i)\b(snmp-server[ \t]+community[ \t]+)` + cliValue),
	regexp.MustCompile(`(?i)\b((?:auth|priv)[ \t]+(?:md5|sha[0-9-]*|des|3des|aes[0-9-]*)[ \t]+(?:[0-9]+[ \t]+)?)` + cliValue),
	// enable secret 5 x, username u privilege 15 secret 9 x, password 7 x,
	// key-string x, community x
	regexp.MustCompile(`(?i)\b((?:secret|password|passwd|passphrase|key-string|community)[ \t]+(?:[0-9][ \t]+)?)` + cliValue),
}

var (
	// A line that runs an SNMP command-line tool: snmpwalk, snmpget,
	// snmpbulkwalk…
	snmpTool = regexp.MustCompile(`(?i)\bsnmp[a-z]*\b`)
	// Its -c community, -A and -X pass phrases and -3m, -3M, -3k, -3K
	// localized or master keys, also without a space (-cx). The flags are
	// case sensitive: -a and -x name algorithms.
	snmpFlag = regexp.MustCompile(`(\s-(?:[cAX]|3[mMkK])[ \t]*)` + cliValue)
)

// CLI replaces the credentials in command-line and device configuration text:
// the community, pass phrase and key options of SNMP command-line tools, and
// the community, secret, password and key lines of device configurations. Use
// it, after String, on text that may hold a command or a configuration line,
// such as job parameters and job errors.
func CLI(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if snmpTool.MatchString(line) {
			lines[i] = replaceKept(snmpFlag, line)
		}
	}
	s = strings.Join(lines, "\n")
	for _, re := range cliSecret {
		s = replaceKept(re, s)
	}
	return s
}

// replaceKept replaces the part of each match of re after its first group,
// unless it already is the placeholder.
func replaceKept(re *regexp.Regexp, s string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		sub := re.FindStringSubmatch(m)
		if sub[0][len(sub[1]):] == Placeholder {
			return m
		}
		return sub[1] + Placeholder
	})
}
