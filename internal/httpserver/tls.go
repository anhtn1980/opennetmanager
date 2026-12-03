package httpserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// Location of the generated certificate below the data directory.
const (
	tlsDir   = "tls"
	certName = "server.crt"
	keyName  = "server.key"
)

// certValidity is the lifetime of a generated certificate, from NotBefore to
// NotAfter; some clients refuse server certificates valid for more than 825 days.
const certValidity = 825 * 24 * time.Hour

// writePEM is replaced in tests to interrupt writing a pair.
var writePEM = writeFile

type certificate struct {
	tls         tls.Certificate
	fingerprint string
	operator    bool
	generated   bool
}

// loadCertificate returns the operator certificate if configured, otherwise the
// self-signed one in dataDir, creating it on first start (SEC-016).
func loadCertificate(c config.TLS, dataDir string, log *slog.Logger, now time.Time) (certificate, error) {
	if c.CertFile != "" || c.KeyFile != "" {
		pair, err := loadPair(c.CertFile, c.KeyFile)
		if err != nil {
			return certificate{}, fmt.Errorf("operator certificate (tls.cert_file, tls.key_file): %w", err)
		}
		if now.After(pair.Leaf.NotAfter) {
			log.Warn("operator TLS certificate has expired", "not_after", pair.Leaf.NotAfter)
		}
		return describe(pair, true, false), nil
	}
	if dataDir == "" {
		return certificate{}, errors.New("a data directory is required for the generated certificate")
	}
	dir := filepath.Join(dataDir, tlsDir)
	certFile, keyFile := filepath.Join(dir, certName), filepath.Join(dir, keyName)

	// The certificate is removed before a new key is written and is written
	// last: without it there is no complete pair, and one is generated.
	_, err := os.Stat(certFile)
	switch {
	case err == nil:
		if err := os.Chmod(keyFile, 0o600); err != nil {
			return certificate{}, fmt.Errorf("generated TLS key: %w (delete %s and %s to generate a new pair)", err, certName, keyName)
		}
		pair, err := loadPair(certFile, keyFile)
		if err != nil {
			return certificate{}, fmt.Errorf("generated certificate in %s: %w (delete %s and %s to generate a new pair)", dir, err, certName, keyName)
		}
		if now.Before(pair.Leaf.NotAfter) {
			for _, h := range c.Hosts {
				if pair.Leaf.VerifyHostname(h) != nil {
					log.Warn("generated TLS certificate does not cover a configured host; delete it to generate a new one", "host", h)
				}
			}
			return describe(pair, false, false), nil
		}
		log.Warn("generated TLS certificate has expired; generating a new one with a new fingerprint")
	case !errors.Is(err, fs.ErrNotExist):
		return certificate{}, fmt.Errorf("generated certificate: %w", err)
	}

	certPEM, keyPEM, err := generate(c.Hosts, now)
	if err != nil {
		return certificate{}, fmt.Errorf("generate certificate: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return certificate{}, fmt.Errorf("create TLS directory: %w", err)
	}
	// An expired certificate must not remain next to the new key.
	if err := os.Remove(certFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return certificate{}, fmt.Errorf("remove the old TLS certificate: %w", err)
	}
	if err := writePEM(keyFile, keyPEM, 0o600); err != nil {
		return certificate{}, fmt.Errorf("write TLS key: %w", err)
	}
	if err := writePEM(certFile, certPEM, 0o644); err != nil {
		return certificate{}, fmt.Errorf("write TLS certificate: %w", err)
	}
	pair, err := loadPair(certFile, keyFile)
	if err != nil {
		return certificate{}, err
	}
	return describe(pair, false, true), nil
}

// loadPair reads a PEM certificate chain and key. Its errors never contain the
// file names: a path setting may hold pasted key material by mistake.
func loadPair(certFile, keyFile string) (tls.Certificate, error) {
	read := func(what, name string) ([]byte, error) {
		data, err := os.ReadFile(name)
		if err != nil {
			var pathErr *fs.PathError
			if errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			return nil, fmt.Errorf("cannot read the %s file: %w", what, err)
		}
		return data, nil
	}
	certPEM, err := read("certificate", certFile)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyPEM, err := read("key", keyFile)
	if err != nil {
		return tls.Certificate{}, err
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	if pair.Leaf == nil {
		if pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0]); err != nil {
			return tls.Certificate{}, err
		}
	}
	return pair, nil
}

func describe(pair tls.Certificate, operator, generated bool) certificate {
	return certificate{tls: pair, fingerprint: fingerprint(pair.Certificate[0]), operator: operator, generated: generated}
}

// fingerprint formats the SHA-256 of a DER certificate as AA:BB:...
func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return strings.ReplaceAll(fmt.Sprintf("% X", sum[:]), " ", ":")
}

// generate creates a self-signed ECDSA P-256 server certificate for hosts.
func generate(hosts []string, now time.Time) (certPEM, keyPEM []byte, err error) {
	if len(hosts) == 0 {
		return nil, nil, errors.New("tls.hosts is empty")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	// Starting in the past tolerates clients whose clock is slightly behind.
	notBefore := now.Add(-time.Hour)
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "OpenNetManager self-signed"},
		NotBefore:             notBefore,
		NotAfter:              notBefore.Add(certValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}

// writeFile replaces name atomically. The temporary file starts with mode 0600,
// so a key is never readable by others.
func writeFile(name string, data []byte, mode os.FileMode) (err error) {
	f, err := os.CreateTemp(filepath.Dir(name), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
