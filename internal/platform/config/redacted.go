package config

import (
	"strconv"
	"strings"
)

// Redacted dumps the effective configuration, one "key: value" line per key.
// Secret values are replaced by a placeholder; unset ones are empty.
func (c *Config) Redacted() string {
	var b strings.Builder
	line := func(name, v string) { b.WriteString(name + ": " + strconv.Quote(v) + "\n") }
	for _, k := range keys {
		line(k.name, k.get(c))
	}
	for _, s := range dsnKeys {
		d := s.configure(c)
		line(s.name, d.Value.String())
		line(s.fileName, d.File)
	}
	line(envMasterKey, c.MasterKey.EnvValue.String())
	return b.String()
}
