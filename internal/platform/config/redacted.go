package config

import (
	"path/filepath"
	"strconv"
	"strings"
)

const hiddenPath = "[not shown: not an absolute path]"

// pathKeys are the keys that name a file holding a key or certificate.
var pathKeys = map[string]bool{"master_key.file": true, "tls.cert_file": true, "tls.key_file": true}

// shownPath hides anything but an absolute path, so that key material pasted
// where a path belongs does not reach the dump.
func shownPath(v string) string {
	if v == "" || strings.HasPrefix(v, "/") || filepath.IsAbs(v) {
		return v
	}
	return hiddenPath
}

// Redacted dumps the effective configuration, one "key: value" line per key.
// Secret values are replaced by a placeholder; unset ones are empty. File paths
// are shown only if absolute.
func (c *Config) Redacted() string {
	var b strings.Builder
	line := func(name, v string) { b.WriteString(name + ": " + strconv.Quote(v) + "\n") }
	for _, k := range keys {
		v := k.get(c)
		if pathKeys[k.name] {
			v = shownPath(v)
		}
		line(k.name, v)
	}
	for _, s := range dsnKeys {
		d := s.configure(c)
		line(s.name, d.Value.String())
		line(s.fileName, shownPath(d.File))
	}
	line(envMasterKey, c.MasterKey.EnvValue.String())
	return b.String()
}
