package boxd

import (
	"fmt"
	"runtime"
	"strings"
	"time"
)

type config struct {
	image        string
	alwaysPull   bool
	env          []string
	cmd          []string
	tmpfs        map[string]string
	ports        []portConfig
	waitStrat    WaitStrategy
	logMode      *LogMode
	healthCheck  *HealthCheck
	build        *buildConfig
	platform     string
	internalLogs bool
	reuse        bool
	reuseTag     []string
}

func (c *config) ilog(t testLogger, args ...any) {
	if c.internalLogs {
		t.Log(args...)
	}
}

func hostPlatform() string {
	return fmt.Sprintf("linux/%s", runtime.GOARCH)
}

func normalizePort(port string) string {
	if strings.Contains(port, "/") {
		return port
	}
	return port + "/tcp"
}

type portConfig struct {
	port    string
	timeout time.Duration
}
