package dockerignore_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/MintzyG/boxd"
)

// TestDockerignore demonstrates that files listed in .dockerignore are excluded
// from the build context. secret.txt exists on disk but is ignored — the app
// returns 404 on /secret because the file never made it into the image.
func TestDockerignore(t *testing.T) {
	c := boxd.Run(t,
		boxd.WithDockerfile("app", boxd.WithBuildLogs()),
		boxd.WithHealthCheck(boxd.HealthCheck{
			Test:     []string{"CMD-SHELL", "wget -qO- http://127.0.0.1:8080 || exit 1"},
			Interval: 2 * time.Second,
			Timeout:  2 * time.Second,
			Retries:  10,
		}),
		boxd.WithPort("8080"),
		boxd.WithWait(boxd.WaitForHealthy(60*time.Second)),
		boxd.WithLogs(boxd.LogAlways),
	)

	resp, err := http.Get("http://" + c.Host + ":" + c.Port("8080") + "/secret")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 (secret.txt excluded by .dockerignore), got %d", resp.StatusCode)
	}
}
