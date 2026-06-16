package grpcutil

import "testing"

func TestClientDialOptions_DefaultInsecureMode(t *testing.T) {
	t.Setenv("GRPC_TLS_ENABLED", "")

	opts, err := ClientDialOptions()
	if err != nil {
		t.Fatalf("expected default client options, got %v", err)
	}
	if len(opts) != 3 {
		t.Fatalf("expected transport, load balancing, and retry options, got %d", len(opts))
	}
}

func TestServerOptions_DefaultInsecureMode(t *testing.T) {
	t.Setenv("GRPC_TLS_ENABLED", "")

	opts, err := ServerOptions()
	if err != nil {
		t.Fatalf("expected default server options, got %v", err)
	}
	if len(opts) != 0 {
		t.Fatalf("expected no server options in insecure mode, got %d", len(opts))
	}
}

func TestServerOptions_TLSMissingCertsFails(t *testing.T) {
	t.Setenv("GRPC_TLS_ENABLED", "true")
	t.Setenv("GRPC_TLS_CERT_FILE", "/tmp/filevault-missing-service.crt")
	t.Setenv("GRPC_TLS_KEY_FILE", "/tmp/filevault-missing-service.key")
	t.Setenv("GRPC_TLS_CA_FILE", "/tmp/filevault-missing-ca.crt")

	if _, err := ServerOptions(); err == nil {
		t.Fatal("expected missing TLS files to fail")
	}
}
