package migrate

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Migration is one parsed migration file.
type Migration struct {
	Version int
	// Name is the file name without the version and the .sql suffix.
	Name string
	Up   string
	// Down is empty when the file has no "-- +migrate Down" section.
	Down string
	// NoTransaction marks a single-statement file that must run outside a
	// transaction, for example CREATE INDEX CONCURRENTLY.
	NoTransaction bool
	// Checksum is the SHA-256 of the file with CRLF line ends read as LF, so
	// that a Windows checkout does not change it.
	Checksum []byte
}

func (m Migration) String() string { return fmt.Sprintf("%04d_%s", m.Version, m.Name) }

var fileName = regexp.MustCompile(`^([0-9]{4})_([a-z0-9]+(?:_[a-z0-9]+)*)\.sql$`)

const marker = "-- +migrate "

// directiveLike matches lines that were probably meant as a marker: a comment
// that starts with "+", "+migr" after comment dashes anywhere in a line, or
// "migrate Up" and the like without the "+". Such a line must be an exact
// marker, or a mistyped Down section would silently become part of Up.
var directiveLike = regexp.MustCompile(`(?i)(^\s*--[-\s]*\+|--[-\s]*\+\s*migr|^\s*--[-\s]*migrate:?\s*(up|down|no\s*transaction)\W*$)`)

// Load parses every *.sql file in the root of fsys and returns the migrations
// in version order. A badly named or badly formed file, or two files with the
// same version, is an error. Gaps between versions are allowed.
func Load(fsys fs.FS) ([]Migration, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	out := make([]Migration, 0, len(names))
	byVersion := map[int]string{}
	for _, n := range names {
		parts := fileName.FindStringSubmatch(n)
		if parts == nil {
			return nil, fmt.Errorf("migration %q: name must be NNNN_<module>_<slug>.sql", n)
		}
		version, err := strconv.Atoi(parts[1])
		if err != nil || version == 0 {
			return nil, fmt.Errorf("migration %q: version must be 0001 or higher", n)
		}
		if other, dup := byVersion[version]; dup {
			return nil, fmt.Errorf("migrations %q and %q have the same version", other, n)
		}
		byVersion[version] = n
		data, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		m, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("migration %q: %w", n, err)
		}
		m.Version, m.Name = version, parts[2]
		out = append(out, m)
	}
	return out, nil
}

func parse(data []byte) (Migration, error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	sum := sha256.Sum256(data)
	m := Migration{Checksum: sum[:]}

	var preamble, up, down strings.Builder
	section := &preamble
	var seenUp, seenDown bool
	for _, line := range strings.SplitAfter(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, marker) {
			if directiveLike.MatchString(trimmed) {
				return m, fmt.Errorf("unknown directive %q: write %q followed by Up, Down or NoTransaction", trimmed, marker)
			}
			section.WriteString(line)
			continue
		}
		switch strings.TrimSpace(strings.TrimPrefix(trimmed, marker)) {
		case "Up":
			if seenUp {
				return m, errors.New(`"-- +migrate Up" must appear once`)
			}
			seenUp, section = true, &up
		case "Down":
			if !seenUp || seenDown {
				return m, errors.New(`"-- +migrate Down" must appear once, after Up`)
			}
			seenDown, section = true, &down
		case "NoTransaction":
			m.NoTransaction = true
		default:
			return m, fmt.Errorf("unknown directive %q", trimmed)
		}
	}
	if !seenUp {
		return m, errors.New(`missing "-- +migrate Up"`)
	}
	if len(statements(preamble.String())) > 0 {
		return m, errors.New(`SQL before "-- +migrate Up"`)
	}
	m.Up, m.Down = up.String(), down.String()
	if err := check("Up", m.Up, m.NoTransaction); err != nil {
		return m, err
	}
	if seenDown {
		if err := check("Down", m.Down, m.NoTransaction); err != nil {
			return m, err
		}
	}
	return m, nil
}

func check(section, sql string, noTx bool) error {
	st := statements(sql)
	if len(st) == 0 {
		return fmt.Errorf("the %s section is empty", section)
	}
	if noTx && len(st) != 1 {
		return fmt.Errorf("a NoTransaction file must have exactly one statement in %s, found %d", section, len(st))
	}
	for _, s := range st {
		words := strings.Fields(strings.ToUpper(s))
		switch word := words[0]; word {
		case "BEGIN", "START", "COMMIT", "END", "ROLLBACK", "ABORT", "SAVEPOINT", "RELEASE":
			return fmt.Errorf("transaction control (%s) is not allowed; the runner owns the transaction", word)
		case "PREPARE":
			// PREPARE <name> AS ... is a prepared statement and is fine.
			if len(words) > 1 && words[1] == "TRANSACTION" {
				return errors.New("transaction control (PREPARE TRANSACTION) is not allowed; the runner owns the transaction")
			}
		}
	}
	return nil
}
