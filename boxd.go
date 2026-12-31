package boxd

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// Run starts a Docker container for the duration of the test.
// The container is removed automatically when the test ends.
// Requires exactly one of WithImage or WithDockerfile.
func Run(t *testing.T, opts ...Option) *Container {
	t.Helper()
	cfg := &config{}
	for _, o := range opts {
		o(cfg)
	}
	if cfg.reuse {
		t.Fatal("boxd: WithReuse only works with Start")
	}

	c, err := start(context.Background(), t, cfg, func(c *Container) {
		logLabel := cfg.image
		if cfg.build != nil {
			logLabel = cfg.build.label()
		}
		startLogs(t, c.d, c.ID, logLabel, cfg.logMode)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Remove(context.Background()) })
	return c
}

// Start is Run without a test: the container lives until Remove is called.
// ctx bounds the start, not the container's life. If Start fails, it leaves
// nothing behind, except a WithReuse container, which others may be using.
// The log options have no effect, use Container.Logs instead.
func Start(ctx context.Context, opts ...Option) (*Container, error) {
	cfg := &config{}
	for _, o := range opts {
		o(cfg)
	}
	return start(ctx, discard{}, cfg, func(*Container) {})
}

// discard is the logger when there is no test to log to.
type discard struct{}

func (discard) Log(...any) {}

// start calls started before it waits for readiness, so that the logs of a
// container that never gets ready are kept. On error it leaves nothing behind,
// except a reused container.
func start(ctx context.Context, t testLogger, cfg *config, started func(*Container)) (*Container, error) {
	if cfg.image != "" && cfg.build != nil {
		return nil, errors.New("boxd: WithImage and WithDockerfile are mutually exclusive")
	}
	if cfg.image == "" && cfg.build == nil {
		return nil, errors.New("boxd: one of WithImage or WithDockerfile is required")
	}
	// Not a permanent decision: nobody has needed this yet. Reuse finds a
	// container by the hash of its options, and processes that build the same
	// Dockerfile at once get different image IDs, so each would start its own.
	// To allow it, hash the build context instead of the image ID.
	if cfg.reuse && cfg.build != nil {
		return nil, errors.New("boxd: WithReuse needs WithImage: WithDockerfile isn't supported yet")
	}

	d := newDockerClient()

	platform := cfg.platform
	if platform == "" {
		platform = hostPlatform()
	}

	cfg.ilog(t, "boxd: platform", platform)

	c := &Container{Host: d.host, d: d}
	image := cfg.image
	if cfg.build != nil {
		cfg.ilog(t, "boxd: building from", cfg.build.label())
		built, err := buildImage(t, ctx, d, cfg.build, platform)
		if err != nil {
			return nil, fmt.Errorf("build failed: %w", err)
		}
		image = built
		c.builtImage = built
		cfg.ilog(t, "boxd: built image", image)
	}

	err := c.launch(ctx, t, image, cfg, platform, started)
	if err != nil {
		if !cfg.reuse { // others may be using a reused one
			_ = c.Remove(context.WithoutCancel(ctx))
		}
		return nil, err
	}
	return c, nil
}

func (c *Container) launch(ctx context.Context, t testLogger, image string, cfg *config, platform string, started func(*Container)) error {
	body := newCreateBody(c.d, image, cfg)
	var err error
	if cfg.reuse {
		c.ID, err = reuseContainer(t, ctx, c.d, body, cfg, platform)
	} else {
		c.ID, err = createContainer(t, ctx, c.d, "", body, cfg, platform)
	}
	if err != nil {
		return err
	}
	cfg.ilog(t, "boxd: container id", c.ID)
	c.Ports, err = inspectContainer(ctx, c.d, c.ID)
	if err != nil {
		return err
	}
	cfg.ilog(t, "boxd: host", c.Host, "ports", c.Ports)

	started(c)

	for _, pc := range cfg.ports {
		cfg.ilog(t, "boxd: waiting for port", pc.port)
		if err := waitForPort(ctx, c, pc); err != nil {
			return fmt.Errorf("port %s never opened: %w", pc.port, err)
		}
	}

	if cfg.waitStrat != nil {
		cfg.ilog(t, "boxd: running wait strategy", cfg.waitStrat)
		if err := cfg.waitStrat.Wait(ctx, c); err != nil {
			return fmt.Errorf("wait failed: %w", err)
		}
	}
	return nil
}
