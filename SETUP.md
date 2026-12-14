# Build and install Codex Async Tasks

This is a setup prompt for an agent or a human operator. Work from a trusted checkout of the selected version. Install only on explicit request. Preserve unrelated Codex settings, other MCP servers, authentication, permissions and shell profiles. Never print the entire configuration or environment.

## 1. Check the target

- Confirm the active Codex home and instruction file against the [MCP guide](https://developers.openai.com/codex/mcp/) and [AGENTS.md guide](https://developers.openai.com/codex/guides/agents-md/). Check for overrides, managed blocks and existing registrations.
- Run `uname -sm` and check for `/bin/bash`. The server needs a Codex CLI with `app-server --stdio`, per-call thread metadata and the experimental thread queue API. The integration test has been exercised with Codex CLI 0.177.4.
- By default the server launches `codex` from PATH. Set `CODEX_ASYNC_TASKS_CLI` in the parent environment to an absolute executable path when a different CLI or launcher is required. It must pass through arguments, stdio, `CODEX_HOME` and `CODEX_SQLITE_HOME`. Shell aliases and functions are not executables. Both Codex processes must see the same home and SQLite directory.
- Check for free space and a private `output-logs` directory in that home. The server creates it with mode 0700. Keep existing user logs.

## 2. Choose a binary

For a [release](https://github.com/aaudin90/codex_async_tasks/releases), download the matching asset and `SHA256SUMS` from the same tag to a new directory. Use `linux` on Linux or `darwin` on macOS. Use `amd64` for x86_64 and `arm64` for arm64 or aarch64. Compare the output of `shasum -a 256 <asset>` with the exact filename in the manifest. Stop on mismatch. Set `binary` to the verified path. Release assets are raw executables. They are not notarized. Follow local security policies or build from source.

To build locally, install Go and Make, then run:

```sh
make test
make build
binary="$PWD/bin/codex-async-tasks"
```

For cross-compilation use `make linux` or `make darwin`. Set `binary` to the appropriate file under `bin/`. Run the remaining steps on the target machine.

## 3. Preview and register

Use Python 3.11 or newer. The registration script edits only the server entry. Manual registration is also possible using the TOML example below.

```sh
home="${CODEX_HOME:-$HOME/.codex}"
python3 -m venv .venv
.venv/bin/python -m pip install -r scripts/requirements.txt
file "$binary"
shasum -a 256 "$binary"
.venv/bin/python scripts/register_codex_async_tasks.py --codex-home "$home"
```

Show the registration preview, destination and checksum. Check existing binaries before replacing them. Stop on a configuration conflict, unknown executable or symlink. For an upgrade, keep a private backup of the previous binary. Skip replacement when hashes match. For an approved install:

```sh
mkdir -p "$home/bin"
staged="$(mktemp "$home/bin/.codex-async-tasks.XXXXXXXX")"
install -m 700 "$binary" "$staged" && mv "$staged" "$home/bin/codex-async-tasks"
.venv/bin/python scripts/register_codex_async_tasks.py --codex-home "$home" --apply
.venv/bin/python scripts/register_codex_async_tasks.py --codex-home "$home"
```

Expect `No changes.` on the final preview. Record the backup path printed for an existing configuration. The equivalent server entry in `$CODEX_HOME/config.toml` is:

```toml
[mcp_servers.codex_async_tasks]
command = "/absolute/path/to/.codex/bin/codex-async-tasks"
env_vars = ["CODEX_HOME", "CODEX_SQLITE_HOME", "CODEX_ASYNC_TASKS_CLI"]
```

## 4. Install the agent instructions

Read [prompts/AGENTS.md](prompts/AGENTS.md) from the same checkout. Preview its insertion into the effective user-level instructions. Copy the complete marked block once, outside any block owned by another installer. On upgrade replace only the section between the matching markers, including the markers. Preserve unrelated instructions. Resolve conflicting timer or blocking-wait instructions with the user. A link alone does not load the policy into Codex. If the user only requested the binary, leave the instructions untouched.

## 5. Verify and roll back

Check `codex mcp get codex_async_tasks` without exposing sensitive settings. Open a fresh session and verify `start_job`, `list_active_jobs`, `get_job`, `latest_job`, `get_job_logs` and `cancel_job`. For an authorized end-to-end test, use a disposable profile and the local test provider:

```sh
ASYNC_TASKS_TEST_BINARY="$home/bin/codex-async-tasks" go test -race -count=1 ./internal/appserver
```

Never send test turns to unrelated chats. To roll back, restore the saved binary, restore the previous server entry after reviewing intervening edits, and remove only the installed prompt block. Preserve other configuration changes and job logs. Restart the MCP connection to load the selected binary.
