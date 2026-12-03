package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// canary must never appear in any output.
const canary = "canary-S3cr3t-7f1a9c"

const canaryDSN = "postgres://onm_app:" + canary + "@db.example.net/onm"

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func load(t *testing.T, yaml string, environ ...string) (*Config, string, error) {
	t.Helper()
	var warn bytes.Buffer
	o := Options{Environ: environ, Warn: &warn}
	if yaml != "" {
		o.File = write(t, yaml)
	}
	c, err := LoadWith(o)
	return c, warn.String(), err
}

func mustLoad(t *testing.T, yaml string, environ ...string) *Config {
	t.Helper()
	c, _, err := load(t, yaml, environ...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDefaults(t *testing.T) {
	c := mustLoad(t, "")
	want := &Config{
		Env:     EnvProd,
		DataDir: "/var/lib/onm",
		Listen:  Listen{HTTPS: ":8443", HTTPRedirect: ":8080", Management: ":9100"},
		TLS:     TLS{Hosts: []string{"localhost", "127.0.0.1", "::1"}},
		HTTP:    HTTP{ShutdownTimeout: 15 * time.Second},
		Log:     Log{Level: "info", Format: "json"},
		Session: Session{IdleTimeout: 30 * time.Minute, AbsoluteTimeout: 12 * time.Hour},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("defaults:\n got %+v\nwant %+v", c, want)
	}
}

// SEC-064: every telemetry switch is off unless the operator turns it on.
func TestTelemetryOffByDefault(t *testing.T) {
	v := reflect.ValueOf(mustLoad(t, "").Telemetry)
	for i := range v.NumField() {
		if !v.Field(i).IsZero() {
			t.Errorf("Telemetry.%s is on by default", v.Type().Field(i).Name)
		}
	}
	for _, k := range keys {
		if strings.HasPrefix(k.name, "telemetry.") && k.def != "false" {
			t.Errorf("%s: default %q", k.name, k.def)
		}
	}
}

func TestPrecedence(t *testing.T) {
	file := "log:\n  level: warn\ndata_dir: /from/file\ntls:\n  hosts: [a.example.net, 192.0.2.1]\nlisten:\nsession:\n  idle_timeout:\n"
	c := mustLoad(t, file, "ONM_LOG_LEVEL=debug", "ONM_DATA_DIR=", "PATH=/bin", "ONM_TEST_DATABASE_URL=x", "ONM_PLUGIN_TMP_DIR=y")
	if c.Log.Level != "debug" || c.DataDir != "/from/file" || c.Listen.HTTPS != ":8443" || c.Session.IdleTimeout != 30*time.Minute {
		t.Errorf("unexpected: %+v", c)
	}
	if got := strings.Join(c.TLS.Hosts, "|"); got != "a.example.net|192.0.2.1" {
		t.Errorf("hosts from file: %s", got)
	}
	c = mustLoad(t, file, "ONM_TLS_HOSTS=b.example.net, ::1", "ONM_TELEMETRY_UPDATE_CHECK=true")
	if got := strings.Join(c.TLS.Hosts, "|"); got != "b.example.net|::1" || !c.Telemetry.UpdateCheck {
		t.Errorf("env: %s %v", got, c.Telemetry.UpdateCheck)
	}
}

func TestSecretFiles(t *testing.T) {
	secret := filepath.ToSlash(write(t, canaryDSN+"\r\n"))
	other := filepath.ToSlash(write(t, "other-dsn"))
	for name, tc := range map[string]struct {
		yaml    string
		environ []string
		want    string
	}{
		"file key":              {"db: {app: {dsn_file: '" + secret + "'}}", nil, canaryDSN},
		"env file":              {"", []string{"ONM_DB_APP_DSN_FILE=" + secret}, canaryDSN},
		"env file beats file":   {"db: {app: {dsn_file: '" + other + "'}}", []string{"ONM_DB_APP_DSN_FILE=" + secret}, canaryDSN},
		"dev value":             {"env: dev\ndb: {app: {dsn: '" + canaryDSN + "'}}", nil, canaryDSN},
		"dev env value":         {"", []string{"ONM_ENV=dev", "ONM_DB_APP_DSN=" + canaryDSN}, canaryDSN},
		"env value beats file":  {"env: dev\ndb: {app: {dsn_file: '" + secret + "'}}", []string{"ONM_DB_APP_DSN=x"}, "x"},
		"env file beats value":  {"env: dev\ndb: {app: {dsn: x}}", []string{"ONM_DB_APP_DSN_FILE=" + secret}, canaryDSN},
		"unset stays unset":     {"", nil, ""},
		"other role unaffected": {"", []string{"ONM_DB_OWNER_DSN_FILE=" + secret}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c := mustLoad(t, tc.yaml, tc.environ...)
			if got := c.Database.App.Value.Reveal(); got != tc.want {
				t.Errorf("app DSN = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInvalid(t *testing.T) {
	empty := filepath.ToSlash(write(t, " \n"))
	big := filepath.ToSlash(write(t, strings.Repeat("a", maxSecretFile+1)))
	dir := filepath.ToSlash(t.TempDir())
	for name, tc := range map[string]struct {
		yaml    string
		environ []string
		want    string
	}{
		"unknown key":          {"nope: 1", nil, `unknown key "nope"`},
		"unknown nested key":   {"log: {levle: info}", nil, `unknown key "log.levle"`},
		"dotted key":           {"log.level: info", nil, "line 1: unknown key in top level (not shown"},
		"DSN as flow key":      {"db: {app: {dsn:" + canaryDSN + "}}", nil, "line 1: unknown key in db.app (not shown"},
		"DSN as block key":     {"db:\n  app:\n    dsn:" + canaryDSN + ":\n", nil, "line 3: unknown key in db.app (not shown"},
		"secret as key":        {canary + ": 1", nil, "unknown key in top level (not shown"},
		"DSN as env name":      {"", []string{"ONM_DB_APP_DSN:" + canaryDSN + "?sslmode=disable"}, "name not shown"},
		"env overrides dev":    {"env: dev\ndb: {app: {dsn: '" + canaryDSN + "'}}", []string{"ONM_ENV=prod"}, "db.app.dsn: a plain-value secret in the file"},
		"idle part minute":     {"session: {idle_timeout: 30m0.5s}", nil, "session.idle_timeout: must be a whole number of minutes"},
		"absolute part hour":   {"session: {absolute_timeout: 90m}", nil, "session.absolute_timeout: must be a whole number of hours"},
		"idle over absolute":   {"session: {idle_timeout: 61m, absolute_timeout: 1h}", nil, "must not exceed session.absolute_timeout"},
		"duplicate key":        {"log: {level: info, level: warn}", nil, `duplicate key "log.level"`},
		"scalar section":       {"log: " + canary, nil, "log (line 1): expected a mapping"},
		"scalar document":      {canary, nil, "top level (line 1): expected a mapping"},
		"mapping value":        {"data_dir: {a: b}", nil, "data_dir (line 1): expected a single value"},
		"alias":                {"data_dir: &a x\nlog: {level: *a}", nil, "aliases are not supported"},
		"bad list item":        {"tls: {hosts: [[a]]}", nil, "list items must be plain strings"},
		"two documents":        {"env: dev\n---\nenv: prod", nil, "only one YAML document"},
		"syntax":               {"env: dev\ndata_dir: *" + canary, nil, "invalid YAML"},
		"unknown env":          {"", []string{"ONM_LOG_LEVLE=" + canary}, "ONM_LOG_LEVLE: unknown environment variable"},
		"env name":             {"env: staging", nil, "env: must be one of"},
		"log level":            {"", []string{"ONM_LOG_LEVEL=" + canary}, "log.level: must be one of"},
		"log format":           {"log: {format: text}", nil, "log.format: must be one of json"},
		"bad duration":         {"", []string{"ONM_SESSION_IDLE_TIMEOUT=" + canary}, "ONM_SESSION_IDLE_TIMEOUT: must be a duration"},
		"bad bool":             {"telemetry: {update_check: " + canary + "}", nil, "telemetry.update_check: must be true or false"},
		"idle low":             {"session: {idle_timeout: 4m59s}", nil, "session.idle_timeout: must be between"},
		"idle high":            {"session: {idle_timeout: 121m}", nil, "session.idle_timeout: must be between"},
		"absolute low":         {"session: {absolute_timeout: 59m}", nil, "session.absolute_timeout: must be between"},
		"absolute high":        {"session: {absolute_timeout: 25h}", nil, "session.absolute_timeout: must be between"},
		"shutdown":             {"http: {shutdown_timeout: 0s}", nil, "http.shutdown_timeout: must be between"},
		"empty data dir":       {`data_dir: ""`, nil, "data_dir: must not be empty"},
		"cert without key":     {"tls: {cert_file: /c.pem}", nil, "set both or neither"},
		"no hosts":             {"", []string{"ONM_TLS_HOSTS=a,,b"}, "tls.hosts: must be"},
		"listen no port":       {"listen: {https: localhost}", nil, "listen.https: must be host:port"},
		"listen port zero":     {"listen: {https: ':0'}", nil, "listen.https: must be host:port"},
		"listen port range":    {"listen: {https: ':65536'}", nil, "listen.https: must be host:port"},
		"listen overlap":       {"listen: {management: '127.0.0.1:8443'}", nil, "listen.https and listen.management: listen addresses overlap"},
		"prod value in file":   {"db: {app: {dsn: '" + canaryDSN + "'}}", nil, "db.app.dsn: a plain-value secret in the file"},
		"test value in file":   {"env: test\ndb: {maint: {dsn: '" + canaryDSN + "'}}", nil, "db.maint.dsn: a plain-value secret in the file"},
		"overridden still bad": {"db: {app: {dsn: '" + canaryDSN + "'}}", []string{"ONM_DB_APP_DSN_FILE=" + empty}, "db.app.dsn: a plain-value secret in the file"},
		"prod value in env":    {"", []string{"ONM_DB_OWNER_DSN=" + canaryDSN}, "ONM_DB_OWNER_DSN: a plain-value secret is allowed in env=dev only"},
		"value and file":       {"env: dev\ndb: {app: {dsn: x, dsn_file: y}}", nil, "db.app.dsn and db.app.dsn_file: set only one"},
		"missing secret":       {"", []string{"ONM_DB_APP_DSN_FILE=" + canaryDSN}, "ONM_DB_APP_DSN_FILE: cannot read secret file"},
		"empty secret":         {"", []string{"ONM_DB_APP_DSN_FILE=" + empty}, "secret file is empty"},
		"huge secret":          {"", []string{"ONM_DB_APP_DSN_FILE=" + big}, "larger than"},
		"secret is dir":        {"", []string{"ONM_DB_APP_DSN_FILE=" + dir}, "not a regular file"},
		"prod master key":      {"", []string{"ONM_MASTER_KEY=" + canary}, "allowed in env=dev only"},
		"test master key":      {"env: test", []string{"ONM_MASTER_KEY=" + canary}, "allowed in env=dev only"},
		"two master keys":      {"env: dev", []string{"ONM_MASTER_KEY=" + canary, "ONM_MASTER_KEY_FILE=/k"}, "set only one"},
		"master key in file":   {"env: dev\nmaster_key: {value: " + canary + "}", nil, `unknown key "master_key.value"`},
	} {
		t.Run(name, func(t *testing.T) {
			c, warn, err := load(t, tc.yaml, tc.environ...)
			var ve *ValidationError
			if c != nil || !errors.As(err, &ve) {
				t.Fatalf("want ValidationError and nil config, got %v, %v", c, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not contain %q", err, tc.want)
			}
			if strings.Contains(err.Error()+warn, canary) {
				t.Errorf("canary leaked: %v %s", err, warn)
			}
		})
	}
}

func TestInclusiveBounds(t *testing.T) {
	for _, yaml := range []string{
		"session: {idle_timeout: 5m}",
		"session: {idle_timeout: 120m}",
		"session: {absolute_timeout: 1h}",
		"session: {idle_timeout: 60m, absolute_timeout: 1h}",
		"session: {absolute_timeout: 24h}",
		"http: {shutdown_timeout: 1s}",
		"http: {shutdown_timeout: 5m}",
	} {
		mustLoad(t, yaml)
	}
}

func TestDumpHidesPastedKeyMaterial(t *testing.T) {
	c := mustLoad(t, "", "ONM_MASTER_KEY_FILE="+canary,
		"ONM_TLS_CERT_FILE=-----BEGIN "+canary, "ONM_TLS_KEY_FILE="+canary)
	dump := c.Redacted()
	if strings.Contains(dump, canary) || strings.Count(dump, hiddenPath) != 3 {
		t.Errorf("dump:\n%s", dump)
	}
	c = mustLoad(t, "master_key: {file: /run/secrets/onm_master_key}")
	if !strings.Contains(c.Redacted(), `master_key.file: "/run/secrets/onm_master_key"`) {
		t.Errorf("absolute path hidden:\n%s", c.Redacted())
	}
}

func TestAllProblemsAtOnce(t *testing.T) {
	_, _, err := load(t, "nope: 1\nlog: {level: loud}\nsession: {idle_timeout: 1m}\ndb: {app: {dsn: x}}", "ONM_NOPE=1", "ONM_HTTP_SHUTDOWN_TIMEOUT=soon")
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) != 6 {
		t.Fatalf("want 6 problems, got %v", err)
	}
}

func TestConfigFile(t *testing.T) {
	if _, err := LoadWith(Options{File: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Error("a named but missing file must fail")
	}
	for _, content := range []string{"", "# only a comment\n", "---\n"} {
		if _, err := LoadWith(Options{File: write(t, content)}); err != nil {
			t.Errorf("%q: %v", content, err)
		}
	}
	t.Setenv("ONM_CONFIG", write(t, "log: {level: error}"))
	c, err := Load()
	if err != nil || c.Log.Level != "error" {
		t.Errorf("Load: %v %v", c, err)
	}
}

func TestListenPortZeroInTest(t *testing.T) {
	mustLoad(t, "env: test\nlisten: {https: '127.0.0.1:0', http_redirect: '127.0.0.1:0', management: '127.0.0.1:0'}")
	mustLoad(t, "listen: {https: '192.0.2.1:443', management: '192.0.2.2:443'}")
}

func TestEnvMasterKeyInDev(t *testing.T) {
	c, warn, err := load(t, "env: dev\nmaster_key: {file: /run/secrets/k}", "ONM_MASTER_KEY="+canary)
	if err != nil {
		t.Fatal(err)
	}
	if c.MasterKey.EnvValue.Reveal() != canary || c.MasterKey.File != "" {
		t.Error("environment key must replace the file")
	}
	if len(c.Warnings) != 1 || !strings.Contains(warn, "WARNING") || strings.Contains(warn, canary) {
		t.Errorf("warning: %q %v", warn, c.Warnings)
	}
}

func TestRedaction(t *testing.T) {
	secret := filepath.ToSlash(write(t, canaryDSN))
	c := mustLoad(t, "env: dev\ndb: {app: {dsn: '"+canaryDSN+"'}, maint: {dsn_file: '"+secret+"'}}",
		"ONM_DB_OWNER_DSN="+canaryDSN, "ONM_MASTER_KEY="+canary)
	dump := c.Redacted()
	for _, want := range []string{`db.app.dsn: "[redacted]"`, `db.owner.dsn: "[redacted]"`, `ONM_MASTER_KEY: "[redacted]"`, secret} {
		if !strings.Contains(dump, want) {
			t.Errorf("dump lacks %q:\n%s", want, dump)
		}
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	logger.Info("cfg", "config", c, "db", c.Database, "key", c.MasterKey.EnvValue)
	slog.New(slog.NewTextHandler(&logs, nil)).Info("cfg", "config", *c)
	js, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	hidden := struct{ s Secret }{c.MasterKey.EnvValue}
	all := dump + logs.String() + string(js)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		all += fmt.Sprintf(verb, c) + fmt.Sprintf(verb, *c) + fmt.Sprintf(verb, c.MasterKey.EnvValue) + fmt.Sprintf(verb, hidden)
	}
	for _, leak := range []string{canary, fmt.Sprintf("%x", canary)} {
		if strings.Contains(all, leak) {
			t.Errorf("canary leaked:\n%s", all)
		}
	}
}

func TestReadmeTableCurrent(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(data), "\r\n", "\n"), ReferenceTable()) {
		t.Error("README.md is stale: run go generate ./internal/platform/config")
	}
}
