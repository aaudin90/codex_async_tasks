# Codex Async Tasks

Write all code, documentation, prompts, tests and commit messages in English. Use Go 1.27.4. Keep this module self-contained.

## Required Codex launch check

Before installing or updating the server, launching Codex, or running an App Server integration test, explicitly ask the user:

> Do you use a wrapper command, alias, shell function or proxy to launch Codex? Which exact command should I use on this machine?

Wait for an explicit answer unless the user has already answered for this machine in the current conversation. Never infer permission to run the raw Codex CLI from PATH or a successful version check. If a wrapper is required, use it for every CLI call, including diagnostics and tests. Stop if it is unavailable. Never fall back to direct execution.

For an approved zsh function, pass `--codex-zsh-function NAME` at MCP startup and set `ASYNC_TASKS_TEST_ZSH_FUNCTION` for integration tests. Do not create a launcher file. Follow [SETUP.md](SETUP.md) to configure the launcher before enabling MCP.

## Development

- Put configuration, wiring and shutdown in cmd/codex-async-tasks. Keep the use case in internal/jobs, the MCP boundary in internal/endpoint, and I/O in internal/command, internal/appserver, internal/entropy and internal/logfiles. Pass dependencies inward.
- Use gofmt, goimports, short package names and a 120-column limit. Separate independent steps with blank lines. Keep orchestration short and put private steps below their caller.
- Name one type per snake_case file. Use typed constants for states. Prefer values and value receivers, reserving pointers for identity, shared mutable state or external resources. Use errors.AsType for typed errors.
- Name dependencies by role (UseCase, Controller, Repository). Keep interfaces at the consumer. Trust wiring inside the application. Validate external input before effects.
- Only the trusted MCP client's per-call metadata identifies the thread. Never infer it from the last active thread or from tool arguments. Never forward process output as instructions. Keep command output in private job logs only. Never log arguments or user content to diagnostics.
- Test behavior with testing in adjacent files. Name cases TestFunction_Condition_ExpectedResult. Run make check. Use a disposable App Server for integration tests. Never inject a test turn into a real conversation.
