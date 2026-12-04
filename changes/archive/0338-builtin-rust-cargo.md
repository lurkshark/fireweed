---
bases:
    AST-004: f2792936
module: assets
phase: applied
run: 20261204T205739-c0fbdbd9cb40746252d88b8a
---

## Motivation

Rust projects can use the proven local Cargo recipe, but users must obtain it
separately. Ship it with Fireweed so a new Rust project can choose it by name
and prove its hooks with Doctor. The design's language support section calls
out Cargo crates as a natural Fireweed module boundary.

## Interface

Use the existing Recipe model and BuiltinRecipe entry point. Publish the name
in init help and copy the embedded project-relative payload through normal init.

## Added

### AST-079
The rust-cargo recipe MUST provide a Cargo workspace and module templates, zoned
as a retained library interface, integration evals, and disposable implementation.
It MUST supply setup, eval, and boundaries hooks, protect its glue, and permit
workers to update the workspace Cargo.lock.

### AST-080
The rust-cargo instructions MUST explain toolchain prerequisites and scratch
setup, naming spec-linked integration evals, and adding a disposable stub behind
a retained signature.

### AST-081
CommandHelp for init MUST list rust-cargo as a built-in recipe.

### AST-082
The Rust eval hook MUST run the requested crate's integration tests and write
JUnit testcase names, classnames, results including ignored tests, and durations
to the requested report path. It MUST preserve test failure exit status.

### AST-083
The project-wide Rust boundaries hook MUST read FIREWEED_BIN modules --json and
report Cargo path dependencies on undeclared Fireweed modules. It MUST report
integration evals that compile source outside their own tests directory, and
prefix each violation with its Fireweed module name.

### AST-084
The Rust bundle MUST supply version-1 Doctor canaries for a covered baseline,
an undeclared module dependency, an eval that reaches past the retained
interface, a failing spec-linked eval, and an unmapped eval. Each nonbaseline
canary MUST trigger its corresponding check, which MUST recover after removal.

## Modified

### AST-004
BuiltinRecipe MUST return the embedded recipes for go, typescript-pnpm, python-uv
and rust-cargo and reject unknown names.

## Removed

## Decisions

The Rust recipe uses one Cargo package per Fireweed module. It reports
integration tests with nextest and checks compile-time source ownership for the
default features and host target.

## Notes

Port the owner-approved local recipe bundle as the starting point. Its source
directory is provided to the implementation worker through
`FIREWEED_RUST_CARGO_PROTOTYPE`. Keep one embedded copy. Use public assets evals
for the bundle and representative hook checks, with a genuine fail-first run
and normal separate audit. Rust-dependent evals may skip when their documented
prerequisites are absent. The acceptance run below may not skip.

Acceptance gate before completing implementation:

1. Build the new product binary with the prescribed Go cache. Keep using the
   pinned controller to drive lifecycle and Verify.
2. Create a fresh Git repository with an initial main branch. Run the new
   product's `fireweed init --recipe rust-cargo --agent codex` with the default
   app, follow the printed setup instructions, and commit the setup in that
   scratch repository.
3. Run that same product's `fireweed doctor --no-agent` in the scratch
   repository. Require both baselines, all four canaries and their recoveries.
   Confirm Doctor leaves no canary modules behind. Record the actual commands,
   tool versions, and result here in Notes. The prior local-recipe proof is
   source material for this change and the built-in must pass independently.

The evals exercise the public assets API and run the returned hooks in
temporary Cargo workspaces. The focused Go run failed for AST-004 and AST-079
through AST-084 because the current product rejects `rust-cargo` and init help
omits it. With `GOCACHE=/tmp/fireweed-rebuild-cache`, the pinned controller's
`fireweed verify builtin-rust-cargo` reported `verify passed (evals)` and
accepted the fail-first evidence.

Implement the bundle in `packages/assets/internal/recipe/recipe.go` and its
embedded `files/` directory. Update init help in
`packages/assets/internal/content/command_help.go`. These paths are in the
assets implementation zone and the existing public interface exposes both
behaviors.

Built the product with `GOCACHE=/tmp/fireweed-rebuild-cache go build -trimpath
-o bin/fireweed .`. Both the product and the pinned controller reported
Fireweed 0.3.0. The tools were Go 1.27.2, Git 2.56.1, rustc 1.96.1, Cargo
1.96.1, cargo-nextest 0.9.150, and Python 3.12.9 on Apple Silicon macOS.
The session's `RUSTUP_TOOLCHAIN=stable` selected the installed Rust 1.96.1.

In the fresh acceptance repository `/tmp/fireweed-rust-cargo-acceptance.amO2Yh`,
ran the following commands with `$product` set to the absolute path to the
new `bin/fireweed`. Added `/target/` to `.gitignore` and described the fixture
in `SYSTEM.md` before committing the setup.

```sh
git init -b main
git -c user.name='Fireweed acceptance' -c user.email=acceptance@example.invalid \
    commit --allow-empty -m 'Initialize acceptance repository'
"$product" init --recipe rust-cargo --agent codex
cargo generate-lockfile --offline
git add .
git -c user.name='Fireweed acceptance' -c user.email=acceptance@example.invalid \
    commit -m 'Set up built-in rust-cargo recipe'
"$product" doctor --no-agent
"$product" modules --json
git worktree list
git --no-optional-locks status --short --branch
"$product" coverage app
```

Doctor exited 0 with ten passing checks. The eval and boundaries baselines
passed. Doctor detected `failing_eval`, `missing_id`, `undeclared`, and
`internal_eval` and reported recovery after each removal. The module graph and
`packages/` contained only `app`, the scratch worktree directory was empty, and
the main checkout was clean at setup commit `dd12252`. Coverage for the default
app exited 0.

With `GOCACHE=/tmp/fireweed-rebuild-cache`, the pinned controller's
`fireweed verify builtin-rust-cargo` reported `verify passed (impl)`.
All 174 assets cases passed, including the Rust hook cases. Verify reported
app budget warnings B02 for APP-103 and APP-104 and B03 for the app's
eval-to-disposable line ratio.

## Audit

No findings; checked AST-004, AST-079, AST-080, AST-081, AST-082, AST-083, AST-084
## Provenance

- evals 2026-12-04T21:04:09.217984Z agent=codex fireweed=0.3.0 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=170 failing=8 passing=162
- audit 2026-12-04T21:04:31.044224Z agent=codex fireweed=0.3.0 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-04T21:39:17.272041Z agent=codex fireweed=0.3.0 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1509 failing=0 passing=1509

