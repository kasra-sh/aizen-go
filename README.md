# aizen-go

Go implementation of the [aizen](../README.md) agent harness.

Normative behavior: [`../specs`](../specs).

## Module

```text
github.com/kasra-sh/aizen-go
```

Current release: **v0.2.0** (see [`version.Version`](version/version.go); keep the git tag in sync).

### Use as a library

```bash
go get github.com/kasra-sh/aizen-go@v0.1.0
```

```go
import (
    "github.com/kasra-sh/aizen-go/config"
    "github.com/kasra-sh/aizen-go/runtime"
    "github.com/kasra-sh/aizen-go/version"
)

_ = version.Version // "0.1.0"
```

Pin a semver tag (`vMAJOR.MINOR.PATCH`). Pre-v1 APIs may change without a major bump; prefer tagged releases over `@latest` / branch tips.

## Packages

| Package | Role |
| --- | --- |
| `config` | YAML/JSON load, validation, model profile policy |
| `session` | Sessions and transcript items |
| `permission` | Allow / ask / deny |
| `tool` | Registry, snapshot, executors |
| `tool/local` | Local read/write/glob/grep/shell for the CLI |
| `provider` | Provider interface, mock, OpenAI-compatible HTTP |
| `hook` | Named lifecycle hooks (drain/step/tool + session/plan/execution) |
| `paths` | Workspace `.aizen` DMZ + global XDG config (`plans/`, `skills/`, `aizen.db`, `credentials`) |
| `skill` | `SKILL.md` loader (DMZ → skillsDirs → global) |
| `store` | Pluggable session + KV persistence (memory default; markdown; SQLite) |
| `mcp` | Optional MCP client (stdio + HTTP) |
| `secret` | Secret vault + `secret.ask` for `${VAR}` templates |
| `runtime` | Drain/step loop, orchestration (`task` / `handoff`) |
| `conformance` | Shared vector runner |

## Example config

Bundled example (OpenRouter coding + optional Tavily MCP):

```text
examples/agent.yaml
```

Copy or point `-config` at it. Set `OPENROUTER_API_KEY` (and optionally `TAVILY_API_KEY`, or let the TUI prompt).

## Test

From this directory (sandbox off / normal local Go cache):

```bash
go test ./...
```

Conformance loads `../specs/conformance/*.json`.

## CLI (Bubble Tea TUI)

Default UI is an OpenCode/Claude-style TUI: streaming chat, **ask / plan / agent** modes (Tab), and a graphical permission dialog for shell/edits/MCP.

Prefer `./run.sh` (or a bin wrapper that execs it): `-workdir` is the **caller’s current directory**, and config defaults to `examples/agent.yaml` next to the script (`AIZEN_CONFIG` overrides).

```bash
# from any project directory
/path/to/aizen-go/run.sh
# or from this repo
./run.sh
```

Release bundles ship the same PWD workdir pattern next to the built binary (`run.sh` + `agent.yaml`). Equivalent manual invoke:

```bash
cd aizen-go
go run ./cmd/aizen -config examples/agent.yaml -workdir /path/to/your/project
```

API key resolution (startup): `-api-key` → config `apiKey` → env (`providers.*.apiKeyEnv`, e.g. `OPENROUTER_API_KEY`) → `{AIZEN_CONFIG_DIR|~/.config/aizen}/credentials`. If still missing, the CLI **prompts** (hidden input on a TTY), saves into global `credentials` (mode `0600`), and sets it for the process. Prompted MCP secrets with `persist: workspace` are saved under `workspaces/{workspaceId}/credentials` and reloaded into the vault for that workspace on later launches (not into process env).

**Persistence (CLI):** each launch opens SQLite at `~/.config/aizen/aizen.db` (or `$AIZEN_CONFIG_DIR/aizen.db`), creates a **new** session, and upserts durable transcripts keyed by `{workdir}/.aizen/workspace_id`. The sidebar lists prior session **titles** for this workspace only (no resume in this cut). Prompt history (Alt+Up/Down) is stored as workspace KV `cli.prompt_history` in the same DB. Library hosts default to an in-memory store unless they set `rt.Store`.

On TUI start with an OpenRouter `baseUrl`, the app refreshes the models catalog from OpenRouter (free + zero data retention + chat, sorted by coding). The session switches to the first entry; `^p` cycles that list. YAML `models` / `model.id` are the offline fallback if the fetch fails.

| Key | Action |
| --- | --- |
| Tab | Cycle mode: ask → plan → agent |
| Enter | Submit message |
| o / a / r | Permission once / always / reject |
| ctrl+p | Open model picker (filter, ↑↓, Enter); in modal: `p` provider, `k` API key |
| ctrl+a | Abort drain |
| ctrl+c | Quit |

Modes: **ask** (read-only + MCP tools), **plan** (inspect, no edits), **agent** (full tools + approvals).

Classic line REPL: add `-plain`.

## Release bundles (Linux / macOS / Windows)

One script cross-compiles a folder + zip with the binary, `agent.yaml`, README, and a run helper:

```bash
cd aizen-go
chmod +x scripts/bundle.sh

# Linux
./scripts/bundle.sh linux amd64
# → dist/linux-amd64/{aizen,agent.yaml,README.txt,run.sh}
# → dist/aizen-linux-amd64.zip

./scripts/bundle.sh linux arm64

# macOS
./scripts/bundle.sh darwin amd64   # Intel
./scripts/bundle.sh darwin arm64   # Apple Silicon
# → dist/darwin-arm64/...
# → dist/aizen-darwin-arm64.zip

# Windows
./scripts/bundle.sh windows amd64
# or: ./scripts/bundle-windows.sh
# → dist/windows-amd64/{aizen.exe,agent.yaml,README.txt,run.bat}
# → dist/aizen-windows-amd64.zip
```

Run from the unpacked folder:

```bash
# Linux / macOS
./run.sh
# or: ./aizen -config agent.yaml -workdir .

# Windows
run.bat
# or: aizen.exe -config agent.yaml -workdir .
```

The app prompts for `OPENROUTER_API_KEY` if unset. Optional MCP search may prompt for `TAVILY_API_KEY`.

## Minimal host sketch

```go
doc, _ := config.LoadFile("examples/agent.yaml")
rt := runtime.New(doc) // memory store by default
// Optional durability: rt.Store, _ = store.OpenSQLite(paths.GlobalDB())
p := provider.NewOpenAI("openai", "https://openrouter.ai/api/v1", "OPENROUTER_API_KEY")
rt.RegisterProvider(p)
sess, _ := rt.Create("openrouter-coding")
reason, _ := rt.Submit(ctx, sess.ID, session.UserInput{Text: "Hello"})
_ = reason
```
