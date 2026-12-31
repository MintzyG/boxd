package boxd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
)

// Container holds the runtime details of a started container.
// From Run it is valid until the test ends, from Start until Remove.
type Container struct {
	// ID is the Docker container ID.
	ID string
	// Host is the hostname to reach the container on, typically "localhost".
	Host string
	// Ports maps container ports (e.g. "5432/tcp") to their host-side port numbers.
	Ports map[string]string
	d     *dockerClient
	// builtImage is the image WithDockerfile built, removed with the container.
	builtImage string
}

// Remove kills and removes the container, and the image if WithDockerfile built it.
// Only needed after Start: Run does it when the test ends.
func (c *Container) Remove(ctx context.Context) error {
	var err error
	if c.ID != "" {
		err = c.d.remove(ctx, c.ID)
	}
	if c.builtImage != "" {
		err = errors.Join(err, c.d.removeImage(ctx, c.builtImage))
	}
	return err
}

// Inspect returns the current runtime state of the container.
func (c *Container) Inspect(ctx context.Context) (ContainerState, error) {
	info, err := c.d.inspect(ctx, c.ID)
	if err != nil {
		return ContainerState{}, err
	}
	return ContainerState{
		Status: info.State.Status,
		Health: info.State.Health.Status,
	}, nil
}

// Logs returns a stream of the container's stdout and stderr.
// The caller is responsible for closing the returned ReadCloser.
func (c *Container) Logs(ctx context.Context) (io.ReadCloser, error) {
	return c.d.logs(ctx, c.ID)
}

// Port returns the host-side port mapped to the given container port.
// Accepts a bare number ("5432") or a full port/protocol pair ("5432/tcp").
// Returns an empty string if the port was not mapped.
func (c *Container) Port(port string) string {
	return c.Ports[normalizePort(port)]
}

// MustPort returns the host-side port mapped to the given container port.
// Calls t.Fatal if the port was not mapped.
func (c *Container) MustPort(t *testing.T, port string) string {
	t.Helper()
	p := c.Ports[normalizePort(port)]
	if p == "" {
		t.Fatalf("boxd: port %s not mapped", port)
	}
	return p
}

// createContainer creates and starts a container. It returns the ID of one that
// was created but didn't start too, for the caller to remove.
func createContainer(t testLogger, ctx context.Context, d *dockerClient, image string, cfg *config, platform string) (string, error) {
	if cfg.build == nil {
		if err := d.pull(ctx, image); err != nil {
			return "", fmt.Errorf("pull failed: %w", err)
		}
		cfg.ilog(t, "boxd: pulled", image)
	}

	hostIP := "127.0.0.1"
	if d.host != "localhost" {
		hostIP = "0.0.0.0" // a remote daemon: its loopback is out of our reach
	}
	bindings := map[string][]portBinding{}
	for _, pc := range cfg.ports {
		bindings[pc.port] = []portBinding{{HostIP: hostIP, HostPort: ""}}
	}

	var hc *healthCheck
	if cfg.healthCheck != nil {
		hc = newHealthCheck(*cfg.healthCheck)
	}
	id, err := d.create(ctx, platform, createBody{
		Image:       image,
		Env:         cfg.env,
		Cmd:         cfg.cmd,
		HostConfig:  hostConfig{PortBindings: bindings},
		Healthcheck: hc,
	})
	if err != nil {
		return "", err
	}
	cfg.ilog(t, "boxd: created", id)

	if err = d.start(ctx, id); err != nil {
		return id, err
	}
	cfg.ilog(t, "boxd: started", id)

	return id, nil
}

func inspectContainer(ctx context.Context, d *dockerClient, id string) (map[string]string, error) {
	info, err := d.inspect(ctx, id)
	if err != nil {
		return nil, err
	}

	ports := map[string]string{}
	for port, bindings := range info.NetworkSettings.Ports {
		if len(bindings) > 0 {
			ports[port] = bindings[0].HostPort
		}
	}
	return ports, nil
}
