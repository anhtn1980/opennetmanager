package scheduler

import (
	"regexp"
	"strings"

	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// Device CLI syntax that carries a credential, which redact.String leaves
// alone (see its package documentation). Job parameters and run errors are
// checked against it as well, failing closed: an ordinary word after
// "password" or "secret" is redacted too.
var cliSecret = []*regexp.Regexp{
	// snmp-server community x, snmp-server user u g v3 auth sha x priv aes y
	regexp.MustCompile(`(?i)\b(snmp-server[ \t]+community[ \t]+)[^\s]+`),
	regexp.MustCompile(`(?i)\b((?:auth|priv)[ \t]+(?:md5|sha[0-9-]*|des|3des|aes[0-9-]*)[ \t]+(?:[0-9]+[ \t]+)?)[^\s]+`),
	// enable secret 5 x, username u privilege 15 secret 9 x, password 7 x,
	// key-string x, community x
	regexp.MustCompile(`(?i)\b((?:secret|password|passwd|passphrase|key-string|community)[ \t]+(?:[0-9][ \t]+)?)[^\s]+`),
}

var (
	// A line that runs a net-snmp tool: snmpwalk, snmpget, snmpbulkwalk…
	snmpTool = regexp.MustCompile(`(?i)\bsnmp[a-z]*\b`)
	// Its -c community and -A, -X passphrases (also -cx). The flags are case
	// sensitive: -a and -x name algorithms.
	snmpFlag = regexp.MustCompile(`(\s-[cAX][ \t]*)[^\s-][^\s]*`)
)

// redactCLI replaces the credentials of device CLI syntax in s.
func redactCLI(s string) string {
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
		if sub[0][len(sub[1]):] == redact.Placeholder {
			return m
		}
		return sub[1] + redact.Placeholder
	})
}
