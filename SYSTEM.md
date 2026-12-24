# Fireweed

Fireweed is a local, language-agnostic Go CLI for checked spec-driven development and regeneration. The unchanged fireweed-design-v1.md is product authority; docs/rebuild/GOAL.md names the current milestone and ACCEPTANCE.md defines ordered milestones and gates, adding no product scope. Record relevant discrepancies briefly in docs/rebuild/DECISIONS.md; add evals only for uncovered design behavior.

## Modules

contracts owns public data, Markdown grammar, IDs, hashes and zones. gitstore owns safe local Git and process primitives. assets owns embedded recipes, playbooks and versions. project owns discovery, projection, validation and authoring. checks owns JUnit coverage, hooks, boundaries, history and doctor. workflow owns claims, lifecycle, provenance and context. runner owns agents, queues, retries, recovery and drills. app composes the CLI. SPEC.md frontmatter is the only graph source.

## Conventions

Module path: github.com/lurkshark/fireweed. Thin api.go facades and public contracts are retained interfaces; all behavior belongs under internal/. Evals import public packages only and use temporary repositories, explicit fixture Git identities, deterministic local hooks and bounded fake agents. No runtime network calls or private implementation tests. Keep dependencies minimal (YAML parser only initially). Never import a public parent from its own internal implementation; shared data belongs in contracts.

Diagnostic codes: an error for a failure that a spec assigns a D006 code carries that code as a `contracts.CodedError`, and wrapping uses `%w` so `contracts.ErrorCode` still reports it. A module that assigns its own code to a wrapped failure supplies the outer code. Once the app reads codes only through `contracts.ErrorCode` (change app-reads-error-codes), error text does not repeat its own code label; the CLI prints the code once.

Fixture notes: canonicalize macOS temporary paths before comparing symlinked locations; parse Git stdout separately from stderr and use `git --no-optional-locks status` for read-only status. Avoid case-only ref names on case-insensitive filesystems. Keep shared facade types in retained model packages to avoid import cycles. Accept the supplied macOS sh diagnosis: fixtures receiving long prompt arguments use Bash or stdin; do not reinterpret it as a timeout or investigate it again.

## Controller and product

The controller is `.fireweed/bin/fireweed`, a separate build of this repository, so a worker's build of the product under test (`bin/fireweed`) never replaces the controller it runs under. PROGRESS records the commit it was built from. Rebuild it from clean committed main with `go build -trimpath -o .fireweed/bin/fireweed .` only when no run or claim is active, then record the commit in PROGRESS. Put `.fireweed/bin` first on worker PATH. FIREWEED_BIN names the executable invoking each hook, and scratch setup copies it into the scratch tree.

## Agent configuration

The two active Codex commands are shell templates in `fireweed.yaml`. Fireweed writes the prompt to a temporary file and the shell redirects it to Codex on stdin. The final `-` tells Codex to read stdin. Keep `{prompt_file}` outside shell quotes so Fireweed can quote the path. This keeps large prompts out of the process argument list.

- Workers and regeneration runs use `codex exec --ephemeral --ignore-user-config -m gpt-6.2-sol -c 'model_reasoning_effort="high"' -s workspace-write - < {prompt_file}`
- Separate restricted auditors use `codex exec --ephemeral --ignore-user-config -m gpt-6.2-astra -c 'model_reasoning_effort="medium"' -s workspace-write - < {prompt_file}`

For an owner-approved drill that explicitly selects `--agent opencode-deepseek-v4-1-flash-high`, use that alias as defined in `fireweed.yaml`. Do not silently change the model or effort or retry indefinitely after an access failure.

The repository owner grants standing authorization across sessions for the configured Codex workers and separate auditors to send the context needed for owner-approved Fireweed changes and drills to OpenAI Codex at `https://chatgpt.com/backend-api/codex`. This includes workers and auditors invoked by `fireweed next` and `fireweed run`. Worker context may include relevant tracked source, interfaces, Specs, evals, change files, operational instructions, playbooks and verification feedback. Auditor context stays restricted to the change, projected spec, target evals and audit playbook. For an approved drill, the regeneration worker may use the Fireweed-built reconstruction workspace, including the target interfaces, Specs and evals, dependency implementations, and required tracked setup and hooks. Keep credentials and unrelated local data out of the submitted context. Obtain owner approval for the underlying change or drill and observe its review stops.

The repository owner also grants standing authorization across sessions to send the drill prompt and permitted contents of the Fireweed-built reconstruction workspace to OpenCode at `https://opencode.ai` for owner-approved drills and reruns that explicitly select `opencode-deepseek-v4-1-flash-high` (`opencode/deepseek-v4.1-flash#high`). This includes the target interfaces, Specs and evals, dependency implementations, and tracked supporting files that remain after applying `drill.exclude` and that the worker may read under `AGENTS.md` and the drill prompt. Keep credentials and unrelated local data out of the submitted context. Obtain owner approval for the underlying drill and observe its review stops.

## Author and worker policy

Authors may commit change files and protected setup or docs on main, between active changes and in separate commits. Only fireweed applies Specs and Decisions, makes phase commits and archives. Workers follow context and zones, never commit, never weaken enforcement, never invoke lifecycle mutators (start, done, release, next, run, abandon) and never edit run, phase or Provenance. Audit stays enabled with separate restricted context. No push, publication or release tags without explicit owner instruction.

## Scope guardrails

- **Scope.** Implement only an owner request, a demonstrated failure or a concrete unmet design clause. Agent suggestions and drill gaps authorize nothing until the owner agrees. Stop and report on a blocked change, an access failure or a decision that needs the owner, and stop when the selected work is done.
- **Reconstruction inputs.** Never use `rebuild-v1` or deleted code as implementation oracles; old spec IDs have no authority. Drills use exactly the input workspace the product builds (RUN-053); nothing else is added or policed.
- **Conventions.** The product never contacts the network or runs fetch/push. Read commands run no hooks/agents and change no files, index or refs; output is deterministic. Check these by review and one app-level PATH-shim eval recording Git/hook/agent invocations, not module specs.
- **Evals.** Use plain Go public-interface tests, temporary repositories, fixture hooks and fake agents. Inject faults through public inputs. No process instrumentation: cgo, syscall/I/O interposers, loader tricks, sandbox profiles, re-signed tools, argv-classifying Git proxies, fsmonitor traps or byte-coverage observers.
- **Specs.** One observable behavior per item, at most three normative clauses and about 80 words. No aliasing, backing-storage, purity or syscall requirements, and no tuning constants or internal mechanics unless a caller can observe them.
- **Environment and processes.** Support macOS/Linux on amd64/arm64 with ordinary full SHA-1 clones. Windows, other architectures, SHA-256/partial/promisor clones, replacement refs, fsmonitor and filters get no special code/evals. Hooks/agents have timeouts and process groups; cancellation kills the group. Escaped/daemonized/reparented processes are a documented limit. No native objects, assembly, cgo or embedded/generated architecture binaries.
- **Cost and corrections.** Own Verify stays under ten minutes, full implementation Verify under 35; aim for at most 15 cases per spec. Do not raise bounds or add instrumentation. After two unsuccessful corrections of one issue, try one simpler approach; if that fails, report and stop.
- **Audit.** Findings identify spec clauses with no asserting test, not helpers, platforms, unnamed edge cases or conventions. Re-audit only IDs with previous findings. At most two findings round trips; anything further becomes Questions and blocks. No replacement change to reset rounds.
- **Authoring.** Read the author-change playbook and projected specs; run context before each step. Motivation names a design/SYSTEM clause or user need. Prefer narrowing with legitimate already_satisfied over extra hardening. Never edit Specs or Decisions by hand. Frozen-eval corrections use audited eval_fix.
- **Enforcement.** P07 and audit bounds stay active. Never alter refs, bounds or requirements to get past a check.
- **Decisions.** Record only missing behavioral choices in one or two sentences; keep module Decisions under about 300 words. Process, fixture and recovery notes belong in change Notes, not Decisions.
- **Drills.** A drill is a measurement, not a gate to force through. Run `fireweed drill <module>`, commit the report it writes, and turn gaps the owner agrees with into ordinary changes. Do not respond to a failing drill with drill-specific features, wrappers, supervisors or prompt tuning, and do not repeat a drill until a change addresses its gaps.
- **Evidence.** Evidence is what fireweed commits: archived changes with Provenance and drill reports in `.fireweed/drills/<module>.md`. Do not write separate handoff, receipt, hash or review files. Keep PROGRESS to the current state and next step.
