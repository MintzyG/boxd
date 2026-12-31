// Example showing how to implement a custom WaitStrategy that waits for a
// specific log line. Uses Container.Logs() — exposed for exactly this use case.
package logwait_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MintzyG/boxd"
	_ "github.com/lib/pq"
)

// waitForLog blocks until the container emits a line containing needle,
// or the timeout expires.
type waitForLog struct {
	needle  string
	timeout time.Duration
}

func WaitForLog(needle string, timeout time.Duration) boxd.WaitStrategy {
	return &waitForLog{needle: needle, timeout: timeout}
}

func (w *waitForLog) Wait(ctx context.Context, c *boxd.Container) error {
	ctx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	rc, err := c.Logs(ctx)
	if err != nil {
		return fmt.Errorf("boxd: could not open log stream: %w", err)
	}
	defer rc.Close()

	found := false
	boxd.ScanLines(rc, func(line string) bool {
		if strings.Contains(line, w.needle) {
			found = true
			return false
		}
		return true
	})
	if found {
		return nil
	}
	return fmt.Errorf("boxd: timeout waiting for log line %q", w.needle)
}

func TestLogWait(t *testing.T) {
	c := boxd.Run(t,
		boxd.WithImage("postgres:16"),
		boxd.WithEnv("POSTGRES_PASSWORD", "pass"),
		boxd.WithPort("5432"),
		boxd.WithWait(WaitForLog("database system is ready to accept connections", 30*time.Second)),
	)

	connStr := fmt.Sprintf("postgres://postgres:pass@%s:%s/postgres?sslmode=disable", c.Host, c.Port("5432"))
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err = db.Ping(); err == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		t.Fatal("ping failed:", err)
	}
}
