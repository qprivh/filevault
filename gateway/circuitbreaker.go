package main

import (
	"context"
	"math"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// retryInterceptor returns a gRPC unary client interceptor that retries
// on transient failures (Unavailable, DeadlineExceeded) with exponential backoff.
func retryInterceptor(maxRetries int, baseDelay time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{},
		cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {

		var err error
		for attempt := 0; attempt <= maxRetries; attempt++ {
			if attempt > 0 {
				delay := time.Duration(math.Pow(2, float64(attempt-1))) * baseDelay
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			err = invoker(ctx, method, req, reply, cc, opts...)
			if err == nil {
				return nil
			}
			if !isRetryable(err) {
				return err
			}
		}
		return err
	}
}

func isRetryable(err error) bool {
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	switch st.Code() {
	case codes.Unavailable, codes.DeadlineExceeded:
		return true
	default:
		return false
	}
}

// circuitBreaker wraps a gRPC client connection and opens the circuit
// after consecutiveFailures errors. After a cooldown period, it allows
// one probe request (half-open).
type circuitBreaker struct {
	mu                   sync.Mutex
	failures             int
	lastFailure          time.Time
	consecutiveFailures  int
	state                string // "closed", "open", "half-open"
}

func newCircuitBreaker() *circuitBreaker {
	return &circuitBreaker{state: "closed"}
}

func (cb *circuitBreaker) call(ctx context.Context, method string, req, reply interface{},
	cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {

	cb.mu.Lock()
	if cb.state == "open" {
		if time.Since(cb.lastFailure) > 5*time.Second {
			cb.state = "half-open"
		} else {
			cb.mu.Unlock()
			return status.Error(codes.Unavailable, "circuit breaker open")
		}
	}
	cb.mu.Unlock()

	err := invoker(ctx, method, req, reply, cc, opts...)

	cb.mu.Lock()
	defer cb.mu.Unlock()
	if err != nil {
		cb.failures++
		cb.consecutiveFailures++
		cb.lastFailure = time.Now()
		if cb.consecutiveFailures >= 20 {
			cb.state = "open"
		}
	} else {
		cb.consecutiveFailures = 0
		if cb.state == "half-open" {
			cb.state = "closed"
			cb.failures = 0
		}
	}
	return err
}
