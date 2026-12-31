package boxd

import (
	"context"
	"fmt"
	"net"
	"time"
)

// WaitStrategy blocks Run until a container is considered ready.
// Implement this interface to define custom readiness checks.
//
// Execution order in Run: port waits (WithPortTimeout) run first, then the
// WaitStrategy. Port waits confirm TCP connectivity; WaitStrategy checks
// application-level readiness (process state, health, log output, etc.).
// Both can be used together, they are not mutually exclusive.
//
// Container.Inspect and Container.Logs are available for custom implementations.
// The ctx passed to Wait is the one given to Start. With Run it never ends, so
// Wait needs its own timeout.
type WaitStrategy interface {
	Wait(ctx context.Context, c *Container) error
}

// WithWait sets the readiness strategy Run will block on after the container starts.
func WithWait(w WaitStrategy) Option {
	return func(c *config) { c.waitStrat = w }
}

func waitForPort(ctx context.Context, c *Container, pc portConfig) error {
	if pc.timeout == 0 {
		return nil
	}
	hostPort, ok := c.Ports[pc.port]
	if !ok {
		return fmt.Errorf("boxd: port %s not mapped", pc.port)
	}
	deadline := time.Now().Add(pc.timeout)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", c.Host+":"+hostPort, time.Second)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("boxd: timeout waiting for port %s", pc.port)
}

type statusWait struct {
	timeout  time.Duration
	interval time.Duration
}

// WaitForRunning waits until the container status is "running".
// An optional second argument sets the poll interval (default 200ms).
func WaitForRunning(timeout time.Duration, interval ...time.Duration) WaitStrategy {
	d := 200 * time.Millisecond
	if len(interval) > 0 {
		d = interval[0]
	}
	return &statusWait{timeout: timeout, interval: d}
}

// poll calls check repeatedly until it returns true, an error, or the timeout expires.
// Returns nil on success, the check error if one occurs, or timeoutErr on timeout.
func poll(ctx context.Context, timeout, interval time.Duration, timeoutErr error, check func() (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		ok, err := check()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return timeoutErr
		case <-time.After(interval):
		}
	}
}

func (w *statusWait) Wait(ctx context.Context, c *Container) error {
	return poll(ctx, w.timeout, w.interval, fmt.Errorf("boxd: timeout waiting for running"), func() (bool, error) {
		info, err := c.d.inspect(ctx, c.ID)
		if err != nil {
			return false, err
		}
		return info.State.Status == "running", nil
	})
}

type healthWait struct {
	timeout  time.Duration
	interval time.Duration
}

// WaitForHealthy waits until Docker reports the container as healthy.
// Requires a healthcheck to be configured via WithHealthCheck.
// An optional second argument sets the poll interval (default 500ms).
func WaitForHealthy(timeout time.Duration, interval ...time.Duration) WaitStrategy {
	d := 500 * time.Millisecond
	if len(interval) > 0 {
		d = interval[0]
	}
	return &healthWait{timeout: timeout, interval: d}
}

func (w *healthWait) Wait(ctx context.Context, c *Container) error {
	return poll(ctx, w.timeout, w.interval, fmt.Errorf("boxd: timeout waiting for healthy"), func() (bool, error) {
		info, err := c.d.inspect(ctx, c.ID)
		if err != nil {
			return false, err
		}
		return info.State.Health.Status == "healthy", nil
	})
}
