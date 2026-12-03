// Package config loads the server configuration from an optional YAML file and
// ONM_* environment variables (the environment wins), validates it and exposes it
// as one typed value. The key reference is in README.md.
package config

//go:generate go run ./gendoc

import "time"

// Env is the deployment environment.
type Env string

// Environments. Prod is the default; unknown values are rejected.
const (
	EnvProd Env = "prod"
	EnvDev  Env = "dev"
	EnvTest Env = "test"
)

// Session timeout bounds (OQ-M1-10, ADR-017).
const (
	MinIdleTimeout     = 5 * time.Minute
	MaxIdleTimeout     = 120 * time.Minute
	MinAbsoluteTimeout = time.Hour
	MaxAbsoluteTimeout = 24 * time.Hour
)

// Config is the effective server configuration.
type Config struct {
	Env       Env
	DataDir   string
	Listen    Listen
	TLS       TLS
	HTTP      HTTP
	Database  Database
	MasterKey MasterKey
	Log       Log
	Session   Session
	Telemetry Telemetry

	// Warnings lists the start-up warnings Load also wrote to its warning writer.
	Warnings []string
}

// Listen holds the listener addresses as host:port.
type Listen struct {
	HTTPS        string
	HTTPRedirect string
	// Management serves /metrics only and must never be published (OQ-M1-02).
	Management string
}

// TLS configures the certificate of the HTTPS listener. CertFile and KeyFile are
// both empty (a self-signed certificate is generated in DataDir) or both set.
type TLS struct {
	CertFile string
	KeyFile  string
	// Hosts are the subject alternative names of the generated certificate.
	Hosts []string
}

// HTTP holds server-wide HTTP settings.
type HTTP struct {
	ShutdownTimeout time.Duration
}

// Database holds one connection source per database role (SPEC-001 §4.18).
type Database struct {
	Owner DSN
	App   DSN
	Maint DSN
}

// DSN is a database connection string. Value is the resolved DSN, whether it was
// read from File or (env=dev only) given directly. It is unset if the role was
// not configured; commands that need the role must check Value.IsSet.
type DSN struct {
	Value Secret
	File  string
}

// MasterKey locates the vault master key. The key file is not read here; the
// vault loads it and checks its permissions (CARD-M1-15).
type MasterKey struct {
	File string
	// EnvValue is the key from ONM_MASTER_KEY; it is only ever set when Env is dev.
	EnvValue Secret
}

// Log configures structured logging.
type Log struct {
	Level  string
	Format string
}

// Session holds the session timeouts.
type Session struct {
	IdleTimeout     time.Duration
	AbsoluteTimeout time.Duration
}

// Telemetry settings are all opt-in: every default is false (SEC-064).
type Telemetry struct {
	UpdateCheck bool
}
