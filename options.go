package boxd

import "time"

// Option configures a container before it is started.
type Option func(*config)

// WithImage sets the Docker image to pull and run.
// Mutually exclusive with WithDockerfile.
func WithImage(image string) Option {
	return func(c *config) { c.image = image }
}

// WithEnv sets an environment variable on the container.
func WithEnv(k, v string) Option {
	return func(c *config) { c.env = append(c.env, k+"="+v) }
}

// WithCmd sets the arguments passed to the image's entrypoint, replacing its default CMD.
func WithCmd(args ...string) Option {
	return func(c *config) { c.cmd = args }
}

// WithHealthCheck attaches a Docker healthcheck to the container.
// Use with WaitForHealthy to block until the container reports healthy.
func WithHealthCheck(hc HealthCheck) Option {
	return func(c *config) { c.healthCheck = &hc }
}

// WithPort exposes a container port and maps it to a random host port.
// Accepts a bare number ("5432") which defaults to TCP, or a full pair ("5432/udp").
// The port is mapped but Run does not wait for it to accept connections.
// Use WithPortTimeout to block until the port is ready.
func WithPort(port string) Option {
	return func(c *config) { c.ports = append(c.ports, portConfig{port: normalizePort(port)}) }
}

// WithPortTimeout exposes a container port and blocks until it accepts TCP connections
// or the timeout expires.
// Accepts a bare number ("5432") which defaults to TCP, or a full pair ("5432/udp").
func WithPortTimeout(port string, timeout time.Duration) Option {
	return func(c *config) {
		c.ports = append(c.ports, portConfig{port: normalizePort(port), timeout: timeout})
	}
}

// WithPlatform overrides the container platform (default: host platform, e.g. "linux/amd64").
func WithPlatform(platform string) Option {
	return func(c *config) { c.platform = platform }
}

// WithInternalLogs enables boxd's own debug logging (platform, pull, create, start, inspect steps).
func WithInternalLogs() Option {
	return func(c *config) { c.internalLogs = true }
}
