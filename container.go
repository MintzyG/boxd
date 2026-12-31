package boxd

import (
	"context"
	"io"
	"testing"
)

// Container holds the runtime details of a started container.
// It is returned by Run and is valid for the lifetime of the test.
type Container struct {
	// ID is the Docker container ID.
	ID string
	// Host is the hostname to reach the container on, typically "localhost".
	Host string
	// Ports maps container ports (e.g. "5432/tcp") to their host-side port numbers.
	Ports map[string]string
	d     *dockerClient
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

func createContainer(t *testing.T, ctx context.Context, d *dockerClient, image string, cfg *config, platform string) string {
	t.Helper()

	if cfg.build == nil {
		if err := d.pull(ctx, image); err != nil {
			t.Fatal("pull failed:", err)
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
		t.Fatal(err)
	}
	cfg.ilog(t, "boxd: created", id)

	if err = d.start(ctx, id); err != nil {
		t.Fatal(err)
	}
	cfg.ilog(t, "boxd: started", id)

	return id
}

func inspectContainer(t *testing.T, ctx context.Context, d *dockerClient, id string) *Container {
	t.Helper()

	info, err := d.inspect(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	ports := map[string]string{}
	for port, bindings := range info.NetworkSettings.Ports {
		if len(bindings) > 0 {
			ports[port] = bindings[0].HostPort
		}
	}

	return &Container{ID: id, Host: d.host, Ports: ports, d: d}
}
