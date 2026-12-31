package boxd

import (
	"context"
	"testing"
)

// Run starts a Docker container for the duration of the test.
// The container is removed automatically when the test ends.
// Requires exactly one of WithImage or WithDockerfile.
func Run(t *testing.T, opts ...Option) *Container {
	t.Helper()
	ctx := context.Background()

	cfg := &config{}
	for _, o := range opts {
		o(cfg)
	}

	if cfg.image != "" && cfg.build != nil {
		t.Fatal("boxd: WithImage and WithDockerfile are mutually exclusive")
	}
	if cfg.image == "" && cfg.build == nil {
		t.Fatal("boxd: one of WithImage or WithDockerfile is required")
	}

	d := newDockerClient()

	platform := cfg.platform
	if platform == "" {
		platform = hostPlatform()
	}

	cfg.ilog(t, "boxd: platform", platform)

	image := cfg.image
	if cfg.build != nil {
		cfg.ilog(t, "boxd: building from", cfg.build.label())
		built, err := buildImage(t, ctx, d, cfg.build, platform)
		if err != nil {
			t.Fatal("build failed:", err)
		}
		image = built
		cfg.ilog(t, "boxd: built image", image)
	} else {
		cfg.ilog(t, "boxd: pulling", image)
	}

	id := createContainer(t, ctx, d, image, cfg, platform)
	cfg.ilog(t, "boxd: container id", id)
	c := inspectContainer(t, ctx, d, id)
	cfg.ilog(t, "boxd: host", c.Host, "ports", c.Ports)

	logLabel := image
	if cfg.build != nil {
		logLabel = cfg.build.label()
	}
	startLogs(t, d, id, logLabel, cfg.logMode)

	for _, pc := range cfg.ports {
		cfg.ilog(t, "boxd: waiting for port", pc.port)
		if err := waitForPort(c, pc); err != nil {
			_ = d.remove(ctx, id)
			t.Fatalf("port %s never opened: %v", pc.port, err)
		}
	}

	if cfg.waitStrat != nil {
		cfg.ilog(t, "boxd: running wait strategy", cfg.waitStrat)
		if err := cfg.waitStrat.Wait(ctx, c); err != nil {
			_ = d.remove(ctx, id)
			t.Fatal("wait failed:", err)
		}
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_ = d.remove(ctx, id)
		if cfg.build != nil {
			_ = d.removeImage(ctx, image)
		}
	})

	return c
}
