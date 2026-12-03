package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
)

// maxSecretFile bounds a secret file.
const maxSecretFile = 64 << 10

const masterKeyWarning = "WARNING: the vault master key is taken from the environment variable " +
	envMasterKey + ". Environment variables leak through process and container inspection. " +
	"This is allowed in env=dev only; use master_key.file (ONM_MASTER_KEY_FILE)."

// envName is what an unknown variable name must look like to be repeated.
var envName = regexp.MustCompile(`^ONM_[A-Z0-9_]{1,60}$`)

// Options are the inputs of LoadWith.
type Options struct {
	File    string    // YAML file; empty means no file
	Environ []string  // "NAME=value" entries, as from os.Environ
	Warn    io.Writer // receives start-up warnings; nil means os.Stderr
}

// ValidationError lists every problem found. It never contains configuration
// values, because any of them may be a misplaced secret.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "invalid configuration:\n  - " + strings.Join(e.Problems, "\n  - ")
}

type problems []string

func (p *problems) add(format string, args ...any) { *p = append(*p, fmt.Sprintf(format, args...)) }

// Load reads the file named by ONM_CONFIG, if any, and the process environment.
func Load() (*Config, error) {
	return LoadWith(Options{File: os.Getenv(envConfigFile), Environ: os.Environ()})
}

// LoadWith builds the configuration from defaults, then the YAML file, then the
// environment. An empty environment variable counts as unset. On failure the
// error is a *ValidationError and the Config is nil.
func LoadWith(o Options) (*Config, error) {
	var p problems
	c := &Config{}
	file := readFile(o.File, &p)
	env := readEnviron(o.Environ, &p)

	invalid := map[string]bool{} // keys that failed to parse are not validated again
	for _, k := range keys {
		if err := k.set(c, k.def); err != nil {
			panic("config: bad default for " + k.name)
		}
		v, ok, source := env[k.env], env[k.env] != "", k.env
		if !ok {
			v, ok = file[k.name]
			source = k.name
		}
		if !ok {
			continue
		}
		if err := k.set(c, v); err != nil {
			p.add("%s: %v", source, err)
			invalid[k.name] = true
		}
	}

	for _, s := range dsnKeys {
		resolveDSN(c, s, file, env, &p)
	}
	if v := env[envMasterKey]; v != "" {
		switch {
		case c.Env != EnvDev:
			p.add("%s: a master key in the environment is allowed in env=dev only; use master_key.file", envMasterKey)
		case env["ONM_MASTER_KEY_FILE"] != "":
			p.add("%s and ONM_MASTER_KEY_FILE: set only one", envMasterKey)
		default:
			// The environment replaces a master_key.file from the YAML file.
			c.MasterKey = MasterKey{EnvValue: NewSecret(v)}
			c.Warnings = append(c.Warnings, masterKeyWarning)
		}
	}
	validate(c, invalid, &p)

	warn := o.Warn
	if warn == nil {
		warn = os.Stderr
	}
	for _, w := range c.Warnings {
		fmt.Fprintln(warn, w)
	}
	if len(p) > 0 {
		return nil, &ValidationError{Problems: p}
	}
	return c, nil
}

// readEnviron picks the ONM_* variables and reports unknown ones.
func readEnviron(environ []string, p *problems) map[string]string {
	known := map[string]bool{envConfigFile: true, envMasterKey: true}
	for _, k := range keys {
		known[k.env] = true
	}
	for _, s := range dsnKeys {
		known[s.env], known[s.fileEnv] = true, true
	}
	env := map[string]string{}
	var unknown []string
	for _, entry := range environ {
		name, v, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, "ONM_") ||
			slices.ContainsFunc(foreignEnvPrefixes, func(pre string) bool { return strings.HasPrefix(name, pre) }) {
			continue
		}
		if !known[name] {
			unknown = append(unknown, name)
			continue
		}
		env[name] = v
	}
	slices.Sort(unknown)
	for _, name := range unknown {
		if !envName.MatchString(name) {
			name = "ONM_… (name not shown: it does not look like a variable name)"
		}
		p.add("%s: unknown environment variable", name)
	}
	return env
}

// resolveDSN applies one DSN. The environment replaces the file as a whole, so a
// variable can override a dsn_file with a dsn and vice versa.
func resolveDSN(c *Config, s secretKey, file, env map[string]string, p *problems) {
	value, path := env[s.env], env[s.fileEnv]
	valueName, pathName := s.env, s.fileEnv
	if value == "" && path == "" {
		value, path = file[s.name], file[s.fileName]
		valueName, pathName = s.name, s.fileName
	}
	// A plain value left in the YAML file is rejected even when overridden.
	if c.Env != EnvDev {
		if file[s.name] != "" {
			p.add("%s: a plain-value secret in the file is allowed in env=dev only; use %s", s.name, s.fileName)
		}
		if env[s.env] != "" {
			p.add("%s: a plain-value secret is allowed in env=dev only; use %s", s.env, s.fileEnv)
		}
	}
	switch {
	case value != "" && path != "":
		p.add("%s and %s: set only one", valueName, pathName)
	case value != "":
		s.configure(c).Value = NewSecret(value)
	case path != "":
		secret, err := readSecretFile(path)
		if err != nil {
			p.add("%s: %v", pathName, err)
			return
		}
		*s.configure(c) = DSN{Value: NewSecret(secret), File: path}
	}
}

// readSecretFile returns the content without surrounding whitespace. Errors name
// neither the path (it may be a secret pasted into the wrong key) nor content.
func readSecretFile(path string) (string, error) {
	data, err := readBounded(path, maxSecretFile)
	if err != nil {
		return "", fmt.Errorf("cannot read secret file: %w", err)
	}
	v := strings.TrimSpace(string(data))
	if v == "" {
		return "", errors.New("secret file is empty")
	}
	return v, nil
}

// readBounded reads a regular file of at most limit bytes. Its errors omit the path.
func readBounded(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, withoutPath(err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, withoutPath(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, withoutPath(err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("larger than %d bytes", limit)
	}
	return data, nil
}

func withoutPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return errors.New("i/o error")
}
