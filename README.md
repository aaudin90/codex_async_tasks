# Codex Async Tasks

Run a Bash command in the background, keep talking to Codex, and receive a completion message in the thread that started the job. Multiple jobs can run at once and finish in any order.

[Install or upgrade](SETUP.md) · [Releases](https://github.com/aaudin90/codex_async_tasks/releases) · [Codex instructions](prompts/AGENTS.md)

## Try it

After installation, open a new Codex session and ask:

> Use Codex Async Tasks to run a five-minute timer. Give me the job ID immediately, let me keep chatting and report when it finishes.

Prefer background execution for commands expected to take more than 15 seconds. Use the standard terminal for shorter commands unless a timer or background execution is requested.

The MCP call is `start_job({"command":"sleep 300"})`. The server returns an eight-digit hexadecimal ID immediately after accepting the job. The command runs in the foreground of its own process group. No polling or helper agent is needed.

## Tools

| Tool | Arguments | Result |
| --- | --- | --- |
| `start_job` | `{"command":"go test ./..."}` | Job ID, initial state and delivery status |
| `list_active_jobs` | `{}` | IDs and states of running or canceling jobs in this thread |
| `get_job` | `{"job_id":"0000af19"}` | State, exit code, delivery and up to 16 KiB of initial output after completion |
| `latest_job` | `{}` | Most recently started job in the thread |
| `get_job_logs` | `{"job_id":"0000af19","lines":20}` | Combined stdout and stderr, up to the last 64 KiB |
| `cancel_job` | `{"job_id":"0000af19"}` | Cancellation request for that process group |

Use the `id` from `start_job` as `job_id`. For logs, choose a positive `lines` or `chars` count (Unicode code points). The default is 50 lines. Check `truncated` and `result.logError` for incomplete output.

States are `running`, `canceling`, `finished`, `failed`, `timed_out`, `canceled` and `unknown`. An exit code of `-1` means there is no normal exit code. Cancellation is asynchronous. A job may finish before the cancellation takes effect. Check its final state by ID.

## How delivery works

```text
Codex thread -- start_job + _meta.threadId --> MCP server -- /bin/bash -c --> job
             <-- job ID -------------------     |                             |
                                                |<----- status and exit code -+
same thread  <-- thread/queue/add or update --- App Server
```

The stdio server reads the caller's trusted `_meta.threadId`. It uses `thread/read` for the working directory and checks `thread/queue/list` before launch. The command starts in `thread.cwd`, which can be a subdirectory of a repository. The server inherits its environment from Codex and passes it to Bash. Use `env_vars` in the MCP configuration for additional environment names. A one-off nonsecret override such as `CGO_ENABLED=0 go test ./...` affects only that invocation.

Each MCP process sends the first result immediately. When another job finishes in that thread, the server looks for its last notification using the queue ID and client message ID from the receipt. If the original text is still pending and unchanged, the server appends the new status using `thread/queue/update`. It sends a new message if the previous one was edited, removed or already dispatched. A new MCP process starts with a new notification.

Updates are serialized per thread in the same process. Codex replaces the entire message without a revision check. An edit or dispatch racing with the update can still conflict. The service does not repeat a write after an ambiguous response.

A short-lived Codex App Server queues one message listing each job ID, state and exit code. The separate server cannot steer the active turn owned by the desktop session. A queued message waits for an idle thread unless the user steers it. It does not include the command or its output. A separate UUID identifies the queue submission. Delivery moves from `pending` to `accepted` or `unconfirmed`. Acceptance confirms a queue receipt. It does not guarantee the model has processed the message. Check `get_job` if delivery is unconfirmed.

Codex checks the external queue periodically. A busy thread can process the notification later and an unloaded thread may need to be reopened. A queued message can start a new model turn and consume tokens. Use saved, non-archived, top-level threads. Keep the MCP connection open. On SIGTERM, interrupt or transport shutdown, the server flushes active logs before canceling command groups. It waits for their final results. After restart, use `get_job` or `get_job_logs` with the original ID in the same thread. Active lists, cancellation and `latest_job` are local to the running server.

## Storage and security

- Use only with trusted local clients and commands. This server runs with the operating system permissions of its own process. It adds no sandbox. Do not expose it to a network. The thread ID is routing metadata, not authentication.
- The default timeout is one hour. Set `args = ["-timeout", "15m"]` in the server section to change it. Use foreground commands. Processes that leave the original group may survive cancellation.
- Each job reserves `$CODEX_HOME/output-logs/<id>.log` using exclusive creation. The default directory is `~/.codex/output-logs`. Permissions are `0700` for the directory and `0600` for files. IDs come from `crypto/rand`. A collision triggers another draw, up to 32 attempts.
- The server writes 4096-byte blocks, flushing the remainder before reads and on completion. A crash can lose buffered output. A new job prunes completed files older than 72 hours. File locks protect active jobs across instances using the same home. There is no size quota. Recovery requires extended attributes on the log filesystem. The private log carries a versioned attribute with the thread hash, job ID, state, exit code and delivery status. A shutdown snapshot reports `canceled`, exit code `-1` and `unconfirmed` until replaced by the final result. Any local thread with the ID can read a legacy log without this attribute. Stripping the attribute has the same effect. Invalid attributes are rejected. Legacy logs and jobs interrupted before a snapshot return `unknown`, exit code `-1` and `unconfirmed`.
- Exact values of recognized sensitive environment variables are masked before storage. Examples include `TOKEN`, `PASSWORD`, `SECRET`, `API_KEY` and `DATABASE_URL`. Inline secrets, transformed values and arbitrary program output can still appear in logs or chat history. Avoid sensitive commands.

## Development and releases

Use Go 1.27.4 or a compatible newer toolchain, Make and Bash. See [SETUP.md](SETUP.md) for the build, installation and verification procedure. The project uses the official Go MCP SDK and the experimental Codex thread queue API.

`make test` runs the Go race detector and vet. `make check` also runs golangci-lint v2. `make integration` runs an isolated local App Server test with a temporary profile and a local model stub. Test the registration utility with `.venv/bin/python -m unittest discover -s tests`.

GitHub Actions tests pull requests and pushes to `main`. A tag matching `vMAJOR.MINOR.PATCH` runs the same checks, builds Linux and macOS binaries for amd64 and arm64, and publishes them with `SHA256SUMS` in a GitHub Release. The release job alone receives write access. Build the same assets locally with `make release VERSION=0.1.0`.
