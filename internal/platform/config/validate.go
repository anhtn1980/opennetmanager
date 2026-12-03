package config

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// validate checks the merged configuration, skipping keys that did not parse.
func validate(c *Config, invalid map[string]bool, p *problems) {
	oneOf := func(name, v string, allowed ...string) {
		if !slices.Contains(allowed, v) {
			p.add("%s: must be one of %s", name, strings.Join(allowed, ", "))
		}
	}
	within := func(name string, v, lo, hi time.Duration) {
		if !invalid[name] && (v < lo || v > hi) {
			p.add("%s: must be between %v and %v", name, lo, hi)
		}
	}
	oneOf("env", string(c.Env), string(EnvProd), string(EnvDev), string(EnvTest))
	oneOf("log.level", c.Log.Level, "debug", "info", "warn", "error")
	oneOf("log.format", c.Log.Format, "json")
	within("http.shutdown_timeout", c.HTTP.ShutdownTimeout, time.Second, 5*time.Minute)
	within("session.idle_timeout", c.Session.IdleTimeout, MinIdleTimeout, MaxIdleTimeout)
	within("session.absolute_timeout", c.Session.AbsoluteTimeout, MinAbsoluteTimeout, MaxAbsoluteTimeout)
	// Session settings count whole minutes and hours (OQ-M1-10).
	whole := func(name string, v, unit time.Duration, units string) {
		if !invalid[name] && v%unit != 0 {
			p.add("%s: must be a whole number of %s", name, units)
		}
	}
	whole("session.idle_timeout", c.Session.IdleTimeout, time.Minute, "minutes")
	whole("session.absolute_timeout", c.Session.AbsoluteTimeout, time.Hour, "hours")
	if !invalid["session.idle_timeout"] && !invalid["session.absolute_timeout"] &&
		c.Session.IdleTimeout > c.Session.AbsoluteTimeout {
		p.add("session.idle_timeout: must not exceed session.absolute_timeout")
	}
	if c.DataDir == "" {
		p.add("data_dir: must not be empty")
	}
	if (c.TLS.CertFile == "") != (c.TLS.KeyFile == "") {
		p.add("tls.cert_file and tls.key_file: set both or neither")
	}
	if slices.ContainsFunc(c.TLS.Hosts, func(h string) bool { return h == "" || strings.ContainsAny(h, " \t\r\n/") }) {
		p.add("tls.hosts: must be a list of host names or IP addresses")
	}
	validateListeners(c, p)
}

func validateListeners(c *Config, p *problems) {
	type listener struct{ name, host, port string }
	var seen []listener
	for _, l := range []struct{ name, addr string }{
		{"listen.https", c.Listen.HTTPS},
		{"listen.http_redirect", c.Listen.HTTPRedirect},
		{"listen.management", c.Listen.Management},
	} {
		host, port, err := net.SplitHostPort(l.addr)
		n, perr := strconv.ParseUint(port, 10, 16)
		// Port 0 (any free port) is useful to tests only.
		if err != nil || perr != nil || (n == 0 && c.Env != EnvTest) {
			p.add("%s: must be host:port or :port with a port from 1 to 65535", l.name)
			continue
		}
		if n == 0 {
			continue
		}
		cur := listener{l.name, host, strconv.FormatUint(n, 10)}
		for _, o := range seen {
			if o.port == cur.port && (o.host == cur.host || wildcard(o.host) || wildcard(cur.host)) {
				p.add("%s and %s: listen addresses overlap", o.name, cur.name)
			}
		}
		seen = append(seen, cur)
	}
}

func wildcard(host string) bool { return host == "" || host == "0.0.0.0" || host == "::" }
