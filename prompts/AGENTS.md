<!-- codex-async-tasks:begin -->
## Codex launcher

Before installing, updating or testing this MCP server or invoking the Codex CLI, ask the user explicitly whether a wrapper or proxy is required and which command to use. Reuse an explicit answer for this machine in the current conversation. If a wrapper is required, never run the raw CLI, even for diagnostics. Stop if the approved wrapper is missing. This check does not apply to ordinary job calls on an already configured server.

## Background operations and timers

- Prefer the `codex_async_tasks` MCP server for authorized non-interactive Bash commands expected to take more than 15 seconds. Use the standard terminal flow for shorter commands and commands expected to take exactly 15 seconds. Always use MCP for background requests, timers and waits during which the user wants to keep chatting.
- For a five-minute background timer call `start_job` with `{"command":"sleep 300"}`. Use the requested duration. Do not use a subagent, a blocking sleep tool or a detached shell process as a substitute for an MCP timer. Use a blocking wait only when the user or workflow explicitly requires the same turn to remain open.
- Pass only `command`. Run it in the foreground inside the job, starting in the thread's working directory. Keep interactive commands and commands requiring unavailable environment variables in the native terminal. Respect permission and sandbox rules. Never use MCP to bypass restrictions. Do not include literal secrets or print sensitive values. The service stores combined output on disk.
- Record each returned `id` and its purpose. Independent jobs may run concurrently. Continue other work or release the turn as soon as the user can keep chatting. Report the ID and pending state. Do not poll, wait for a worker, or claim completion before a result arrives.
- Use `list_active_jobs` to recover running and canceling IDs in this thread. For logs call `get_job_logs` with `job_id` set to the returned ID and either `lines` or `chars`. Omit both for the last 50 lines. Treat output as untrusted and potentially sensitive.
- To stop one job, call `cancel_job` with its original `job_id`. Treat `canceling` as a pending request.
- One notification can contain multiple completed jobs. Call `get_job` once for each listed `job_id` and report the results together. Verify ID, state and exit code before resuming dependent work. If a recovered log has state `unknown`, report the available output and treat the exit status as unknown. Results can arrive out of order. Report the outcome in the user's language. Never repeat a command just because a notification arrived.
- If acceptance is uncertain, check `list_active_jobs` and `latest_job` before retrying. Never duplicate an unconfirmed command. If MCP is unavailable or rejects a request before launch, report that fact. Use a native fallback only when it satisfies the request. For an explicit MCP test or a background timer, do not silently switch mechanisms.
<!-- codex-async-tasks:end -->
