package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// maxKeyFile bounds how much of a key file is read.
const maxKeyFile = 4096

// LoadMasterKey reads the master key named by the configuration and derives
// its KEK (SEC-013). The file must be a regular file of mode 0400 or 0600
// owned by the user the server runs as, holding at least 32 bytes. A key
// written as a line of text (base64 or hex) may end with one line break,
// which is ignored; raw random bytes are used exactly as stored, even when
// the last byte happens to be a line break. The
// environment value is accepted in env=dev only (the configuration loader
// already warns about it at every start). Errors name the file but never its
// contents.
func LoadMasterKey(mk config.MasterKey, env config.Env) (*Key, error) {
	switch {
	case mk.File != "" && mk.EnvValue.IsSet():
		return nil, errors.New("vault: set either master_key.file or ONM_MASTER_KEY, not both")
	case mk.File != "":
		material, err := readKeyFile(mk.File)
		if err != nil {
			return nil, err
		}
		defer Zero(material)
		return DeriveKey(material)
	case mk.EnvValue.IsSet():
		if env != config.EnvDev {
			return nil, errors.New("vault: a master key from the environment is allowed in env=dev only")
		}
		material := trimLineBreak([]byte(mk.EnvValue.Reveal()))
		defer Zero(material)
		return DeriveKey(material)
	default:
		return nil, errors.New("vault: no master key configured; set master_key.file (ONM_MASTER_KEY_FILE)")
	}
}

func readKeyFile(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is the operator's configuration
	if err != nil {
		return nil, fmt.Errorf("vault: master key file %s: %w", path, errors.Unwrap(err))
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("vault: master key file %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("vault: master key file %s is not a regular file", path)
	}
	if perm := info.Mode().Perm(); perm != 0o400 && perm != 0o600 {
		return nil, fmt.Errorf("vault: master key file %s has mode %04o; it must be 0400 or 0600", path, perm)
	}
	if err := checkOwner(info); err != nil {
		return nil, fmt.Errorf("vault: master key file %s: %w", path, err)
	}
	material, err := io.ReadAll(io.LimitReader(f, maxKeyFile+1))
	if err != nil {
		Zero(material)
		return nil, fmt.Errorf("vault: master key file %s: %w", path, err)
	}
	if len(material) > maxKeyFile {
		Zero(material)
		return nil, fmt.Errorf("vault: master key file %s is larger than %d bytes", path, maxKeyFile)
	}
	material = trimLineBreak(material)
	if len(material) == 0 {
		return nil, fmt.Errorf("vault: master key file %s is empty", path)
	}
	if len(material) < keySize {
		Zero(material)
		return nil, fmt.Errorf("vault: master key file %s holds %d bytes; at least %d are required", path, len(material), keySize)
	}
	return material, nil
}

// trimLineBreak drops one final line break from a key that is printable
// ASCII text. Binary material is returned unchanged.
func trimLineBreak(b []byte) []byte {
	text := bytes.TrimSuffix(b, []byte("\n"))
	text = bytes.TrimSuffix(text, []byte("\r"))
	if len(text) == len(b) {
		return b
	}
	for _, c := range text {
		if c < 0x20 || c > 0x7e {
			return b
		}
	}
	return text
}
