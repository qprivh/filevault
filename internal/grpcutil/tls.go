package grpcutil

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"

	"google.golang.org/grpc"
	_ "google.golang.org/grpc/balancer/roundrobin"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	defaultCAFile      = "/certs/grpc/ca.crt"
	defaultCertFile    = "/certs/grpc/service.crt"
	defaultKeyFile     = "/certs/grpc/service.key"
	defaultServerName  = "filevault.local"
	tlsMinVersionLabel = "TLS 1.2"
	roundRobinConfig   = `{"loadBalancingConfig":[{"round_robin":{}}]}`
)

func ClientDialOptions() ([]grpc.DialOption, error) {
	transport, err := clientTransportCredentials()
	if err != nil {
		return nil, err
	}
	return []grpc.DialOption{
		grpc.WithTransportCredentials(transport),
		grpc.WithDefaultServiceConfig(roundRobinConfig),
		RetryDialOption(),
	}, nil
}

func ServerOptions() ([]grpc.ServerOption, error) {
	if !tlsEnabled() {
		return nil, nil
	}

	cert, caPool, err := loadTLSMaterial()
	if err != nil {
		return nil, err
	}

	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
		ClientCAs:    caPool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}
	return []grpc.ServerOption{grpc.Creds(credentials.NewTLS(cfg))}, nil
}

func clientTransportCredentials() (credentials.TransportCredentials, error) {
	if !tlsEnabled() {
		return insecure.NewCredentials(), nil
	}

	cert, caPool, err := loadTLSMaterial()
	if err != nil {
		return nil, err
	}

	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		RootCAs:      caPool,
		Certificates: []tls.Certificate{cert},
		ServerName:   getEnv("GRPC_TLS_SERVER_NAME", defaultServerName),
	}
	return credentials.NewTLS(cfg), nil
}

func loadTLSMaterial() (tls.Certificate, *x509.CertPool, error) {
	cert, err := tls.LoadX509KeyPair(
		getEnv("GRPC_TLS_CERT_FILE", defaultCertFile),
		getEnv("GRPC_TLS_KEY_FILE", defaultKeyFile),
	)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("load gRPC TLS key pair: %w", err)
	}

	caBytes, err := os.ReadFile(getEnv("GRPC_TLS_CA_FILE", defaultCAFile))
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("read gRPC TLS CA: %w", err)
	}
	caPool := x509.NewCertPool()
	if ok := caPool.AppendCertsFromPEM(caBytes); !ok {
		return tls.Certificate{}, nil, fmt.Errorf("parse gRPC TLS CA")
	}
	return cert, caPool, nil
}

func tlsEnabled() bool {
	switch strings.ToLower(getEnv("GRPC_TLS_ENABLED", "false")) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func TLSModeDescription() string {
	if tlsEnabled() {
		return "mTLS enabled (" + tlsMinVersionLabel + "+)"
	}
	return "insecure transport"
}
