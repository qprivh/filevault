// Package tls provides shared TLS configuration helpers for gRPC services.
//
// In dev mode (TLS_ENABLED=false or unset), services use insecure credentials.
// In production (TLS_ENABLED=true), they load cert/key files from the paths
// set via TLS_CERT_FILE and TLS_KEY_FILE env vars.
//
// Client-side (DialOption) uses TLS_CA_CERT_FILE and TLS_SERVER_NAME env vars
// to verify the server identity. When TLS_CA_CERT_FILE is unset it falls back
// to the system CA pool. When TLS_SERVER_NAME is unset, hostname verification
// is skipped (less secure — prefer to set it).
package tls

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ServerOption returns a gRPC ServerOption for the given mode.
// When TLS is disabled, it returns a plain (insecure) option.
// When enabled, it loads the cert/key from TLS_CERT_FILE / TLS_KEY_FILE.
func ServerOption() (grpc.ServerOption, error) {
	if !isTLSEnabled() {
		return grpc.Creds(insecure.NewCredentials()), nil
	}
	certFile := mustEnv("TLS_CERT_FILE")
	keyFile := mustEnv("TLS_KEY_FILE")
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load TLS cert/key: %w", err)
	}
	return grpc.Creds(credentials.NewServerTLSFromCert(&cert)), nil
}

// DialOption returns a gRPC DialOption for the given mode.
// When TLS is disabled, it returns insecure.WithTransportCredentials.
// When enabled, it loads the system CA pool (or a custom CA from
// TLS_CA_CERT_FILE) and verifies the server name from TLS_SERVER_NAME.
func DialOption() (grpc.DialOption, error) {
	if !isTLSEnabled() {
		return grpc.WithTransportCredentials(insecure.NewCredentials()), nil
	}

	// Load CA certificate pool.
	certPool, err := loadCACertPool()
	if err != nil {
		return nil, fmt.Errorf("load CA cert pool: %w", err)
	}

	serverName := os.Getenv("TLS_SERVER_NAME")
	creds := credentials.NewClientTLSFromCert(certPool, serverName)
	return grpc.WithTransportCredentials(creds), nil
}

// loadCACertPool returns a x509.CertPool. If TLS_CA_CERT_FILE is set, it
// appends that CA cert to the system pool. Otherwise it returns the system
// pool alone.
func loadCACertPool() (*x509.CertPool, error) {
	pool, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("load system CA pool: %w", err)
	}
	if caFile := os.Getenv("TLS_CA_CERT_FILE"); caFile != "" {
		caPEM, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read CA cert file: %w", err)
		}
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("no valid CA cert found in %s", caFile)
		}
	}
	return pool, nil
}

func isTLSEnabled() bool {
	return os.Getenv("TLS_ENABLED") == "true"
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("TLS is enabled but %s is not set", key))
	}
	return v
}
