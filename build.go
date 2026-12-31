package boxd

import (
	"archive/tar"
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type buildConfig struct {
	context    string
	dockerfile string
	noCache    bool
	buildLogs  bool
}

// BuildOption configures a Dockerfile build.
type BuildOption func(*buildConfig)

// WithDockerfileName overrides the Dockerfile name within the build context (default "Dockerfile").
func WithDockerfileName(name string) BuildOption {
	return func(bc *buildConfig) { bc.dockerfile = name }
}

// WithNoCache disables Docker's layer cache for this build.
func WithNoCache() BuildOption {
	return func(bc *buildConfig) { bc.noCache = true }
}

// WithBuildLogs enables streaming of Docker build output to t.Log.
func WithBuildLogs() BuildOption {
	return func(bc *buildConfig) { bc.buildLogs = true }
}

// WithDockerfile builds an image from a local Dockerfile and runs it.
// contextPath is the build context directory. Defaults to "Dockerfile".
// Mutually exclusive with WithImage.
func WithDockerfile(contextPath string, opts ...BuildOption) Option {
	return func(c *config) {
		bc := &buildConfig{context: contextPath, dockerfile: "Dockerfile"}
		for _, o := range opts {
			o(bc)
		}
		c.build = bc
	}
}

func (bc *buildConfig) label() string {
	return bc.context + "/" + bc.dockerfile
}

func buildImage(t testLogger, ctx context.Context, d *dockerClient, bc *buildConfig, platform string) (string, error) {
	if _, err := os.Stat(bc.context); err != nil {
		return "", fmt.Errorf("boxd: build context not found: %s", bc.context)
	}
	return d.build(ctx, tarDir(bc.context), bc.dockerfile, bc.noCache, bc.buildLogs, platform, t)
}

func readDockerignore(dir string) []string {
	f, err := os.Open(filepath.Join(dir, ".dockerignore"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var patterns []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns
}

// isIgnored processes .dockerignore patterns in order; last match wins.
// Supports negation (!pattern), double-star (**), and root anchoring (/pattern).
func isIgnored(patterns []string, relPath string) bool {
	ignored := false
	for _, p := range patterns {
		negate := strings.HasPrefix(p, "!")
		if negate {
			p = p[1:]
		}
		if matchDockerignore(p, relPath) {
			ignored = !negate
		}
	}
	return ignored
}

func matchDockerignore(pattern, relPath string) bool {
	// Root-anchored: /foo only matches at the top level.
	rootAnchored := strings.HasPrefix(pattern, "/")
	if rootAnchored {
		pattern = pattern[1:]
	}

	// Double-star: match any depth.
	if strings.Contains(pattern, "**") {
		return matchDoubleStar(pattern, relPath)
	}

	// Exact or glob match against the full path.
	if matched, _ := filepath.Match(pattern, relPath); matched {
		return true
	}

	// Pattern matches a directory prefix (e.g. "vendor" matches "vendor/foo.go").
	first := strings.SplitN(relPath, string(filepath.Separator), 2)[0]
	if matched, _ := filepath.Match(pattern, first); matched {
		// Root-anchored patterns only match the top-level component.
		// Non-root-anchored bare names (no /) also match any top-level prefix.
		if rootAnchored || !strings.Contains(pattern, "/") {
			return true
		}
	}

	return false
}

func matchDoubleStar(pattern, relPath string) bool {
	patParts := strings.Split(filepath.ToSlash(pattern), "/")
	pathParts := strings.Split(filepath.ToSlash(relPath), "/")
	return matchParts(patParts, pathParts)
}

func matchParts(pat, path []string) bool {
	for len(pat) > 0 && len(path) > 0 {
		if pat[0] == "**" {
			// ** matches zero or more path segments.
			if len(pat) == 1 {
				return true
			}
			for i := range path {
				if matchParts(pat[1:], path[i:]) {
					return true
				}
			}
			return false
		}
		matched, _ := filepath.Match(pat[0], path[0])
		if !matched {
			return false
		}
		pat, path = pat[1:], path[1:]
	}
	return len(pat) == 0 && len(path) == 0
}

func tarDir(dir string) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		patterns := readDockerignore(dir)
		tw := tar.NewWriter(pw)
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			if rel == "." {
				return nil
			}
			if isIgnored(patterns, rel) {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			hdr, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			hdr.Name = rel
			if err = tw.WriteHeader(hdr); err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(tw, f)
			return err
		})
		if err != nil {
			pw.CloseWithError(err)
			return
		}
		pw.CloseWithError(tw.Close())
	}()
	return pr
}
