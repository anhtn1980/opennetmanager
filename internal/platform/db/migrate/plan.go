package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
)

// Errors returned by Up and Down; test with errors.Is.
var (
	ErrChecksumMismatch = errors.New("applied migration has changed")
	ErrOutOfOrder       = errors.New("pending migration is older than an applied one")
	ErrUnknownApplied   = errors.New("database has a migration this binary does not know")
	ErrDownNotAllowed   = errors.New("down migrations are allowed with env dev or test only")
	ErrNoDown           = errors.New("migration has no down section")
)

// relaxed reports whether env permits dev/test behaviour. Empty means prod.
func relaxed(env string) (bool, error) {
	switch env {
	case "", "prod":
		return false, nil
	case "dev", "test":
		return true, nil
	default:
		return false, fmt.Errorf("unknown environment %q (want prod, dev or test)", env)
	}
}

// pending compares the files with the ledger (version to checksum) and returns
// the migrations to apply, in version order. A problem is reported before
// anything is applied.
func pending(files []Migration, applied map[int][]byte, env string) ([]Migration, error) {
	lax, err := relaxed(env)
	if err != nil {
		return nil, err
	}
	maxApplied := 0
	versions := make([]int, 0, len(applied))
	for v := range applied {
		versions = append(versions, v)
		maxApplied = max(maxApplied, v)
	}
	sort.Ints(versions)

	known := map[int]bool{}
	var out []Migration
	for _, m := range files {
		known[m.Version] = true
		sum, done := applied[m.Version]
		switch {
		case done && !bytes.Equal(sum, m.Checksum):
			return nil, fmt.Errorf("%w: %s (ledger checksum %x, file checksum %x); "+
				"restore the original file and put the change in a new migration", ErrChecksumMismatch, m, sum, m.Checksum)
		case !done:
			if m.Version < maxApplied && !lax {
				return nil, fmt.Errorf("%w: %s is pending but version %04d is already applied "+
					"(allowed only with ONM_ENV=dev or test)", ErrOutOfOrder, m, maxApplied)
			}
			out = append(out, m)
		}
	}
	for _, v := range versions {
		if !known[v] && !lax {
			return nil, fmt.Errorf("%w: version %04d is in the ledger; start a binary that contains it "+
				"(ignored only with ONM_ENV=dev or test)", ErrUnknownApplied, v)
		}
	}
	return out, nil
}
