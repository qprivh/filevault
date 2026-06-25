package main

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
)

func TestCircuitBreakerAllowsProbeAfterCooldown(t *testing.T) {
	cb := newCircuitBreaker()
	cb.state = cbOpen
	cb.lastFailure = time.Now().Add(-cbCooldown - time.Millisecond)
	cb.consecutiveFailures = cbFailureThreshold

	attempts := 0
	err := cb.call(context.Background(), "/test.Service/Method", nil, nil, nil,
		func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			attempts++
			return nil
		})
	if err != nil {
		t.Fatalf("expected probe to succeed after cooldown, got %v", err)
	}
	if attempts != 1 {
		t.Fatalf("expected one probe attempt, got %d", attempts)
	}
	if cb.state != cbClosed {
		t.Fatalf("expected circuit to close after successful probe, got %q", cb.state)
	}
}
