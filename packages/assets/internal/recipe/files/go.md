# Go recipe

Create a Go module with `go mod init <module-path>` if the project has no `go.mod` yet. For a repository with several Go modules, create a workspace with `go work init` and add each module with `go work use <directory>`. Adapt the hook command and `go mod download` setup command to the chosen module or workspace layout; setup runs after a Go module exists.

The dependency graph is derived from `FIREWEED_BIN modules --json`: build each module's `depends_on` edges and `zones` from the returned graph, including its `dir`. Set the `interface` zone to the Go packages other modules' evals may import, and put tests in the `evals` zone. The boundaries hook combines that graph with the workspace `go.mod` module path. Keep `api.go` as the thin retained facade and put implementation under `internal/`.

When naming Go eval tests, a letter immediately before a spec prefix prevents ID matching. Test_GRT_001_Name matches GRT-001; TestGRT001 does not match GRT-001.

For missing behavior, keep the retained `api.go` function as a delegation point and put the temporary stub in a new disposable `internal/` file. For example, with module path `example.com/myproject`:

`api.go` (retained interface):

```go
package myproject

import "example.com/myproject/internal/errorcode"

func ErrorCode(err error) string { return errorcode.From(err) }
```

`internal/errorcode/errorcode.go` (new disposable stub):

```go
package errorcode

func From(err error) string { return "" } // Temporary until implementation.
```

During implementation, replace the disposable stub with the required behavior while leaving the retained `api.go` facade unchanged.

## Optional shared Go build cache

The managed build cache is disabled by default. To opt in, add a `build` section
like this to `fireweed.yaml`.

```yaml
build:
  cache:
    key: go1.26-linux-amd64
    variable: GOCACHE
    min_free_bytes: 1073741824
  tools: [go]
  env:
    EXAMPLE_BUILD_MODE: "local"
    EXAMPLE_LEGACY_FLAG: null
```

Choose a cache key that describes compatible builds, including the Go toolchain
version, target platform and architecture, and relevant build settings. Use a
different key when those settings change compatibility. Fireweed shares entries
with the same key across linked worktrees of the repository and sets `GOCACHE`
to the managed directory for ordinary workers and build hooks.

`min_free_bytes` is the optional minimum free disk space in bytes required to
use the cache. The example requires 1 GiB. Doctor checks the executables listed
in `build.tools` on the controller's `PATH`. In `build.env`, a string overrides
an inherited value and YAML `null` removes the variable from the child
environment. The example uses synthetic variable names. Keep real credentials
out of the tracked configuration and let `build.cache` set `GOCACHE`.

If your worker sandbox needs a mount, pass `{build_cache}` as an argument in
`agent.wrap`. Have the wrapper mount that host directory read-write at the same
absolute path inside the sandbox so `GOCACHE` resolves there. Fireweed excludes
the ordinary cache from restricted audit, challenge review, and drill inputs.
The wrapper should skip the cache mount when it receives an empty path.

Run `fireweed doctor` to check controller and worker sandbox write access.
Use `fireweed cache` to inspect usage and `fireweed cache clean --dry-run` to
preview cleanup.
