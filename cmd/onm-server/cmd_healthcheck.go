package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

func init() {
	Register(Command{Name: "healthcheck", Summary: "probe /health on this host's HTTPS listener (container health check)", Run: runHealthcheck})
}

// envListenHTTPS is the variable of the listen.https configuration key.
const envListenHTTPS = "ONM_LISTEN_HTTPS"

// runHealthcheck answers 0 when GET /health on the local HTTPS listener returns
// 200. The container image has no shell or HTTP client, so the Compose health
// check runs this (CARD-M1-46). It only reaches a loopback address, sends no
// credentials and reads only the status code.
func runHealthcheck(ctx context.Context, args []string, _, stderr io.Writer) int {
	flags := flag.NewFlagSet("onm-server healthcheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	addr := flags.String("addr", "", "HTTPS listener to probe (default: "+envListenHTTPS+", else :8443)")
	timeout := flags.Duration("timeout", 3*time.Second, "time limit for the request")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	if *addr == "" {
		*addr = os.Getenv(envListenHTTPS)
	}
	if *addr == "" {
		*addr = ":8443"
	}
	target, err := loopbackTarget(*addr)
	if err != nil {
		fmt.Fprintf(stderr, "onm-server healthcheck: %v\n", err)
		return 2
	}
	if err := probe(ctx, "https://"+target+"/health", *timeout); err != nil {
		fmt.Fprintf(stderr, "onm-server healthcheck: %v\n", err)
		return 1
	}
	return 0
}

// loopbackTarget turns a listen address into a loopback host:port. A wildcard
// or empty host becomes 127.0.0.1; any other host must be a loopback IP.
func loopbackTarget(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "", fmt.Errorf("listen address %q is not host:port", addr)
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	default:
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return "", fmt.Errorf("listen address %q is not a loopback or wildcard address", addr)
		}
	}
	return net.JoinHostPort(host, port), nil
}

func probe(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			// The server's own certificate is usually self-signed and names the
			// host's public names, not the loopback address probed here.
			// Nothing secret is sent and only the status code is read.
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}, //nolint:gosec // loopback liveness probe, see above
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/health answered %d", resp.StatusCode)
	}
	return nil
}
