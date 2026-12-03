package config

import (
	"fmt"
	"strings"
)

// ReferenceTable renders the Markdown table of all keys and their defaults that
// gendoc writes into README.md.
func ReferenceTable() string {
	var b strings.Builder
	b.WriteString("| YAML key | Environment variable | Default | Description |\n|---|---|---|---|\n")
	row := func(name, env, def, doc string) {
		cell := func(s string) string {
			if s == "" {
				return "—"
			}
			return "`" + s + "`"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", cell(name), cell(env), cell(def), doc)
	}
	for _, k := range keys {
		row(k.name, k.env, k.def, k.doc)
	}
	for _, s := range dsnKeys {
		row(s.name, s.env, "", s.valueDoc)
		row(s.fileName, s.fileEnv, "", s.fileDoc)
	}
	row("", envMasterKey, "", "The master key itself. `env=dev` only; warns at every start.")
	row("", envConfigFile, "", "Path of the optional YAML file.")
	return b.String()
}
