// Command gendoc rewrites the key reference table in the config package README.
// Run it from internal/platform/config (go generate does).
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

const (
	begin = "<!-- BEGIN KEYS (go generate) -->\n"
	end   = "<!-- END KEYS -->"
)

func main() {
	if err := run("README.md"); err != nil {
		fmt.Fprintln(os.Stderr, "gendoc:", err)
		os.Exit(1)
	}
}

func run(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	head, rest, ok := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), begin)
	_, tail, ok2 := strings.Cut(rest, end)
	if !ok || !ok2 {
		return fmt.Errorf("%s: table markers not found", path)
	}
	return os.WriteFile(path, []byte(head+begin+config.ReferenceTable()+end+tail), 0o644)
}
