package config

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// key describes one configuration key. This table is the single source for
// parsing, defaults, Redacted and the reference table in README.md.
type key struct {
	name string // dotted path in the YAML file
	env  string // environment variable
	def  string // default, in the same syntax as the environment variable
	doc  string
	// set parses v into c. Its error must not repeat v.
	set func(c *Config, v string) error
	// get renders the effective value; secrets render as a placeholder.
	get func(c *Config) string
}

// secretKey describes a secret that can be given as a file path or, with
// restrictions, as a plain value.
type secretKey struct {
	name      string // dotted YAML path of the plain value
	fileName  string // dotted YAML path of the file path
	env       string
	fileEnv   string
	valueDoc  string
	fileDoc   string
	configure func(c *Config) *DSN
}

func str(name, env, def, doc string, field func(*Config) *string) key {
	return key{name, env, def, doc,
		func(c *Config, v string) error { *field(c) = v; return nil },
		func(c *Config) string { return *field(c) },
	}
}

func duration(name, env, def, doc string, field func(*Config) *time.Duration) key {
	return key{name, env, def, doc,
		func(c *Config, v string) error {
			d, err := time.ParseDuration(v)
			if err != nil {
				return errors.New(`must be a duration such as "30m" or "12h"`)
			}
			*field(c) = d
			return nil
		},
		func(c *Config) string { return field(c).String() },
	}
}

func boolean(name, env, def, doc string, field func(*Config) *bool) key {
	return key{name, env, def, doc,
		func(c *Config, v string) error {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return errors.New("must be true or false")
			}
			*field(c) = b
			return nil
		},
		func(c *Config) string { return strconv.FormatBool(*field(c)) },
	}
}

// list is a comma-separated string, or a YAML sequence in the file.
func list(name, env, def, doc string, field func(*Config) *[]string) key {
	return key{name, env, def, doc,
		func(c *Config, v string) error {
			items := []string{}
			for _, item := range strings.Split(v, ",") {
				items = append(items, strings.TrimSpace(item))
			}
			*field(c) = items
			return nil
		},
		func(c *Config) string { return strings.Join(*field(c), ",") },
	}
}

var keys = []key{
	str("env", "ONM_ENV", string(EnvProd), "Deployment environment: `prod`, `dev` or `test`.",
		func(c *Config) *string { return (*string)(&c.Env) }),
	str("data_dir", "ONM_DATA_DIR", "/var/lib/onm", "Writable directory for server data, including generated TLS material.",
		func(c *Config) *string { return &c.DataDir }),
	str("listen.https", "ONM_LISTEN_HTTPS", ":8443", "HTTPS listener (UI and API).",
		func(c *Config) *string { return &c.Listen.HTTPS }),
	str("listen.http_redirect", "ONM_LISTEN_HTTP_REDIRECT", ":8080", "HTTP listener that only redirects to HTTPS.",
		func(c *Config) *string { return &c.Listen.HTTPRedirect }),
	str("listen.management", "ONM_LISTEN_MANAGEMENT", ":9100", "Management listener for `/metrics`. Never publish it.",
		func(c *Config) *string { return &c.Listen.Management }),
	str("tls.cert_file", "ONM_TLS_CERT_FILE", "", "Operator certificate (PEM). Set together with `tls.key_file`; empty means self-signed.",
		func(c *Config) *string { return &c.TLS.CertFile }),
	str("tls.key_file", "ONM_TLS_KEY_FILE", "", "Operator private key (PEM) file path.",
		func(c *Config) *string { return &c.TLS.KeyFile }),
	list("tls.hosts", "ONM_TLS_HOSTS", "localhost,127.0.0.1,::1", "Names and IPs in the generated certificate (list, or comma-separated).",
		func(c *Config) *[]string { return &c.TLS.Hosts }),
	duration("http.shutdown_timeout", "ONM_HTTP_SHUTDOWN_TIMEOUT", "15s", "Graceful shutdown limit, 1s to 5m.",
		func(c *Config) *time.Duration { return &c.HTTP.ShutdownTimeout }),
	str("master_key.file", "ONM_MASTER_KEY_FILE", "", "Path of the vault master key file (Docker secret).",
		func(c *Config) *string { return &c.MasterKey.File }),
	str("log.level", "ONM_LOG_LEVEL", "info", "`debug`, `info`, `warn` or `error`.",
		func(c *Config) *string { return &c.Log.Level }),
	str("log.format", "ONM_LOG_FORMAT", "json", "Only `json` is supported.",
		func(c *Config) *string { return &c.Log.Format }),
	duration("session.idle_timeout", "ONM_SESSION_IDLE_TIMEOUT", "30m", "Session idle timeout, 5m to 120m in whole minutes, at most the absolute timeout.",
		func(c *Config) *time.Duration { return &c.Session.IdleTimeout }),
	duration("session.absolute_timeout", "ONM_SESSION_ABSOLUTE_TIMEOUT", "12h", "Session absolute timeout, 1h to 24h in whole hours.",
		func(c *Config) *time.Duration { return &c.Session.AbsoluteTimeout }),
	boolean("telemetry.update_check", "ONM_TELEMETRY_UPDATE_CHECK", "false", "Opt-in update check. Nothing phones home by default.",
		func(c *Config) *bool { return &c.Telemetry.UpdateCheck }),
}

func dsnKey(role, upper string, field func(*Config) *DSN) secretKey {
	return secretKey{
		name:      "db." + role + ".dsn",
		fileName:  "db." + role + ".dsn_file",
		env:       "ONM_DB_" + upper + "_DSN",
		fileEnv:   "ONM_DB_" + upper + "_DSN_FILE",
		valueDoc:  "DSN of the `onm_" + role + "` role as a plain value. Rejected unless `env=dev`.",
		fileDoc:   "File containing the DSN of the `onm_" + role + "` role.",
		configure: field,
	}
}

var dsnKeys = []secretKey{
	dsnKey("owner", "OWNER", func(c *Config) *DSN { return &c.Database.Owner }),
	dsnKey("app", "APP", func(c *Config) *DSN { return &c.Database.App }),
	dsnKey("maint", "MAINT", func(c *Config) *DSN { return &c.Database.Maint }),
}

const (
	// envConfigFile names the optional YAML file read by Load.
	envConfigFile = "ONM_CONFIG"
	// envMasterKey holds the master key itself; env=dev only (SEC-013).
	envMasterKey = "ONM_MASTER_KEY"
)

// foreignEnvPrefixes are ONM_* namespaces that do not configure the server: test
// harness variables and the variables of the plugin protocol (SPEC-003).
var foreignEnvPrefixes = []string{"ONM_TEST_", "ONM_PLUGIN_"}
