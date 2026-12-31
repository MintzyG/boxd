# boxd

boxd is a minimal Go library for running Docker containers in tests. It aims to do what [testcontainers-go](https://github.com/testcontainers/testcontainers-go) does, but with zero dependencies and a small, auditable surface area.

If you want container-based integration tests without pulling in a large dependency tree, boxd is for you.

## Install

```
go get github.com/MintzyG/boxd
```

## Quick start

```go
func TestMyService(t *testing.T) {
    c := boxd.Run(t,
        boxd.WithImage("redis:7-alpine"),
        boxd.WithPortTimeout("6379", 10*time.Second),
    )

    addr := c.Host + ":" + c.Port("6379")
    // connect, run your tests, container is removed when the test ends
}
```

`Run` pulls the image if needed, starts the container, waits for the port, and registers cleanup, all in one call.

Without a `*testing.T`, or to share one container between tests, use `Start` and remove it yourself:

```go
c, err := boxd.Start(ctx, boxd.WithImage("redis:7-alpine"), boxd.WithPort("6379"))
if err != nil {
    return err
}
defer c.Remove(context.Background())
```

If Docker can't be reached, `errors.Is(err, boxd.ErrNoDocker)` is true, so you can skip the test instead of failing it. If your user isn't allowed to use it, the error is `boxd.ErrNoPermission` instead.

A test stopped by Ctrl+C or a timeout can't remove its container. To remove everything boxd left behind, `WithReuse` containers included:

```
docker rm -fv $(docker ps -aq --filter label=boxd)
docker image prune -af --filter label=boxd
```

## Extending boxd

boxd is designed to be wrapped. If your tests use the same service repeatedly, build a typed helper around it:

```go
// myredis/myredis.go
type RedisContainer struct{ *boxd.Container }

func Run(t *testing.T) *RedisContainer {
    return &RedisContainer{boxd.Run(t,
        boxd.WithImage("redis:7-alpine"),
        boxd.WithPortTimeout("6379", 10*time.Second),
    )}
}

func (c *RedisContainer) Addr() string {
    return c.Host + ":" + c.Port("6379")
}
```

See [`examples/postgres`](examples/postgres) for a full example with `ConnStr()`, `DB()`, and `Clean()` helpers.

## Options

| Option                                | Description                                                                                                                  |
|---------------------------------------|------------------------------------------------------------------------------------------------------------------------------|
| `WithImage(image, alwaysPull...)`     | Run an image, pulled if it's missing, or always with `true`. Mutually exclusive with `WithDockerfile`.                       |
| `WithDockerfile(ctx, ...BuildOption)` | Build from a local Dockerfile and run it. Accepts `WithDockerfileName`, `WithNoCache`, and `WithBuildLogs` as build options. |
| `WithDockerfileName(name)`            | Override the Dockerfile name (default `"Dockerfile"`). Pass as a `BuildOption` to `WithDockerfile`.                          |
| `WithNoCache()`                       | Disable Docker layer cache. Pass as a `BuildOption` to `WithDockerfile`.                                                     |
| `WithBuildLogs()`                     | Stream Docker build output to `t.Log`. Pass as a `BuildOption` to `WithDockerfile`.                                          |
| `WithEnv(k, v)`                       | Set an environment variable.                                                                                                 |
| `WithCmd(args...)`                    | Set the arguments passed to the image's entrypoint, replacing its default `CMD`.                                             |
| `WithTmpfs(path)`                     | Keep a directory of the container in memory. It's empty every time the container starts.                                     |
| `WithPort(port)`                      | Expose a port (`"5432"` or `"5432/udp"`). Bare numbers default to TCP. Port is mapped but not waited on.                     |
| `WithPortTimeout(port, timeout)`      | Like `WithPort`, but blocks until the port accepts TCP connections or the timeout expires.                                   |
| `WithHealthCheck(HealthCheck{...})`   | Attach a Docker healthcheck.                                                                                                 |
| `WithWait(strategy)`                  | Block until a readiness strategy passes.                                                                                     |
| `WithLogs(mode)`                      | Stream logs. `LogAlways` streams in real time, `LogOnFailure` dumps on test failure.                                         |
| `WithPlatform(platform)`              | Override the target platform (default: host platform, e.g. `"linux/amd64"`, `"linux/arm64"`).                                |
| `WithInternalLogs()`                  | Enable boxd's own debug logging (platform, pull, create, ports, wait steps) to `t.Log`.                                      |
| `WithReuse(tag...)`                   | Reuse the running container started with the same options, and `tag` if given. Only with `Start` and `WithImage`.            |

## Container methods

| Method                  | Description                                                                                                        |
|-------------------------|--------------------------------------------------------------------------------------------------------------------|
| `Port(port)`            | Returns the host-side port mapped to the given container port. Returns `""` if not mapped.                         |
| `MustPort(t, port)`     | Like `Port`, but calls `t.Fatal` if the port is not mapped.                                                        |
| `Remove(ctx)`           | Kills and removes the container. Only needed after `Start`, `Run` does it when the test ends.                      |
| `Inspect(ctx)`          | Returns `ContainerState` with `Status` and `Health` fields. Use in custom `WaitStrategy` implementations.          |
| `Logs(ctx)`             | Returns a log stream (`io.ReadCloser`). Use in custom `WaitStrategy` implementations (e.g. wait for a log line).   |
| `ScanLines(rc, fn)`     | Reads Docker's multiplexed log stream, calling `fn(line) bool` per line. Return `false` from `fn` to stop early.   |

## Wait strategies

| Strategy                  | Description                                                                  |
|---------------------------|------------------------------------------------------------------------------|
| `WaitForHealthy(timeout)` | Wait until Docker reports the container healthy. Requires `WithHealthCheck`. |
| `WaitForRunning(timeout)` | Wait until the container status is `running`.                                |

## Examples

- [`examples/basic`](examples/basic) - pull an image and hit an HTTP endpoint
- [`examples/dockerfile`](examples/dockerfile) - build and run a local Dockerfile
- [`examples/named-dockerfile`](examples/named-dockerfile) - build from a non-default Dockerfile name
- [`examples/dockerignore`](examples/dockerignore) - demonstrate `.dockerignore` excluding files from the build context
- [`examples/postgres`](examples/postgres) - typed Postgres wrapper with `ConnStr()`, `DB()`, and `Clean()` helpers
- [`examples/log-wait`](examples/log-wait) - custom `WaitStrategy` that blocks until a log line appears