package boxd

import "time"

// Option configures a container before it is started.
type Option func(*config)

// WithImage sets the Docker image to run. It's pulled only if it isn't on the
// machine yet. Pass true for alwaysPull to update a tag that moves, like latest.
// Mutually exclusive with WithDockerfile.
func WithImage(image string, alwaysPull ...bool) Option {
	return func(c *config) {
		c.image = image
		c.alwaysPull = len(alwaysPull) > 0 && alwaysPull[0]
	}
}

// WithEnv sets an environment variable on the container.
func WithEnv(k, v string) Option {
	return func(c *config) { c.env = append(c.env, k+"="+v) }
}

// WithCmd sets the arguments passed to the image's entrypoint, replacing its default CMD.
func WithCmd(args ...string) Option {
	return func(c *config) { c.cmd = args }
}

// WithTmpfs keeps a directory of the container in memory. It's empty every time
// the container starts.
func WithTmpfs(path string) Option {
	return func(c *config) {
		if c.tmpfs == nil {
			c.tmpfs = map[string]string{}
		}
		c.tmpfs[path] = "" // no mount options
	}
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

// WithReuse makes Start reuse the container that was started with the same
// options, by this process or another, and leaves it running for the next one.
// Different options get another container, and so does a different tag: use one
// to keep apart containers that are configured the same.
//
// The container is called boxd-<hash>. It stays until Remove, which removes it
// for everyone. Run doesn't accept WithReuse, since it removes its container,
// and WithDockerfile isn't supported with it yet.
func WithReuse(tag ...string) Option {
	return func(c *config) { c.reuse, c.reuseTag = true, tag }
}
