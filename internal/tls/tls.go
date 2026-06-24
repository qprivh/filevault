// Package tls provides shared TLS configuration helpers for gRPC services.
//
// In dev mode (TLS_ENABLED=false or unset), services use insecure credentials.
// In production (TLS_ENABLED=true), they load cert/key files from the paths
// set via TLS_CERT_FILE and TLS_KEY_FILE env vars.
package tls

import (
	"crypto/tls"
	"fmt"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ServerOption returns a gRPC ServerOption for the given mode.
// When tlsEnabled is false, it returns a plain (insecure) option.
// When true, it loads the cert/key from TLS_CERT_FILE / TLS_KEY_FILE.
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
// When tlsEnabled is false, it returns insecure.WithTransportCredentials.
// When true, it loads the system CA pool and enables TLS.
func DialOption() (grpc.DialOption, error) {
	if !isTLSEnabled() {
		return grpc.WithTransportCredentials(insecure.NewCredentials()), nil
	}
	creds := credentials.NewClientTLSFromCert(nil, "")
	return grpc.WithTransportCredentials(creds), nil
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
