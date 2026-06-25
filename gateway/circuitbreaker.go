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

const (
	cbClosed   = "closed"
	cbOpen     = "open"
	cbHalfOpen = "half-open"

	cbFailureThreshold = 20
	cbCooldown         = 5 * time.Second
)

// circuitBreaker wraps a gRPC client connection and opens the circuit
// after consecutiveFailures errors. After a cooldown period, it allows
// exactly one probe request (half-open) via a token channel.
type circuitBreaker struct {
	mu                  sync.Mutex
	failures            int
	lastFailure         time.Time
	consecutiveFailures int
	state               string

	// halfOpenTok is a buffered channel (cap 1) that gates half-open probes.
	// Only one goroutine can hold the token at a time.
	halfOpenTok chan struct{}
}

func newCircuitBreaker() *circuitBreaker {
	cb := &circuitBreaker{
		state:       cbClosed,
		halfOpenTok: make(chan struct{}, 1),
	}
	cb.halfOpenTok <- struct{}{}
	return cb
}

func (cb *circuitBreaker) call(ctx context.Context, method string, req, reply interface{},
	cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {

	// Pre-flight check: is the circuit open?
	cb.mu.Lock()
	switch cb.state {
	case cbOpen:
		if time.Since(cb.lastFailure) <= cbCooldown {
			cb.mu.Unlock()
			return status.Error(codes.Unavailable, "circuit breaker open")
		}
		// Cooldown expired — prepare to probe by transitioning to half-open.
		// Only one caller should attempt the probe; the rest are fast-rejected.
		cb.state = cbHalfOpen
		cb.mu.Unlock()

		// Acquire the half-open token with a short timeout so we don't block
		// indefinitely if the token was already taken.
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-cb.halfOpenTok:
			// We hold the token — we are the designated probe.
			timer.Stop()
		case <-timer.C:
			return status.Error(codes.Unavailable, "circuit breaker open")
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}

		// Execute the probe request.
		err := invoker(ctx, method, req, reply, cc, opts...)

		// Release the token so the next probe (on next cooldown expiry) can proceed.
		select {
		case cb.halfOpenTok <- struct{}{}:
		default:
		}

		// Update circuit state based on probe result.
		cb.mu.Lock()
		if err != nil {
			cb.failures++
			cb.consecutiveFailures++
			cb.lastFailure = time.Now()
			if cb.consecutiveFailures >= cbFailureThreshold {
				cb.state = cbOpen
			} else {
				// Probe failed but below threshold — stay half-open for another probe.
				cb.state = cbHalfOpen
			}
		} else {
			cb.consecutiveFailures = 0
			cb.failures = 0
			cb.state = cbClosed
		}
		cb.mu.Unlock()
		return err

	case cbHalfOpen:
		cb.mu.Unlock()
		return status.Error(codes.Unavailable, "circuit breaker half-open, retry later")

	default: // closed
		cb.mu.Unlock()
	}

	// Normal path: circuit is closed, execute the request.
	err := invoker(ctx, method, req, reply, cc, opts...)

	cb.mu.Lock()
	defer cb.mu.Unlock()
	if err != nil {
		cb.failures++
		cb.consecutiveFailures++
		cb.lastFailure = time.Now()
		if cb.consecutiveFailures >= cbFailureThreshold {
			cb.state = cbOpen
		}
	} else {
		cb.consecutiveFailures = 0
	}
	return err
}
