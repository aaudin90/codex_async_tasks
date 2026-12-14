package command

import (
	"strings"
	"testing"
	"time"
)

func TestRun_InlineOverride_AffectsOnlyOneInvocation(t *testing.T) {
	t.Setenv("ASYNC_TASKS_MODE", "default")
	runner := Runner{Timeout: time.Minute}
	override := runScript(t, runner, `ASYNC_TASKS_MODE=fast /bin/bash -c 'printf %s "$ASYNC_TASKS_MODE"'`)
	next := runScript(t, runner, `printf %s "$ASYNC_TASKS_MODE"`)
	if override.Output != "fast" || next.Output != "default" {
		t.Fatal("unexpected environment scope")
	}
}

func TestRun_InheritedSecrets_RedactsBothStreams(t *testing.T) {
	t.Setenv("EXAMPLE_TOKEN", "demo-token")
	t.Setenv("EXAMPLE_API_KEY", "demo-key")
	runner := Runner{Timeout: time.Minute}
	script := `printf 'out=%s' "$EXAMPLE_TOKEN"; printf ' err=%s' "$EXAMPLE_API_KEY" >&2; exit 7`
	result := runScript(t, runner, script)
	if result.ExitCode != 7 || result.Output != "out=[REDACTED] err=[REDACTED]" {
		t.Fatal("unexpected redaction in combined output")
	}
}

func TestRun_OverlappingSecrets_RedactsUnion(t *testing.T) {
	t.Setenv("EXAMPLE_PASSWORD", "alpha-bravo")
	t.Setenv("EXAMPLE_SECRET", "bravo-charlie")
	result := runScript(t, Runner{Timeout: time.Minute}, "printf alpha-bravo-charlie")
	if result.Output != "[REDACTED]" {
		t.Fatal("exposed part of an overlapping secret")
	}
}

func TestRun_SecretCrossesLimit_HidesPrefix(t *testing.T) {
	t.Setenv("EXAMPLE_TOKEN", "example-token-across-cutoff")
	script := `printf '%16370s%s' x "$EXAMPLE_TOKEN"`
	result := runScript(t, Runner{Timeout: time.Minute}, script)
	if !result.Truncated || strings.TrimSpace(result.Output) != "x[REDACTED]" {
		t.Fatal("unsafe result at output boundary")
	}
}

func TestRun_NumberedKeyAndDatabaseURL_RedactsKnownValues(t *testing.T) {
	t.Setenv("EXAMPLE_API_KEY_LOCAL", "demo-local-key")
	t.Setenv("EXAMPLE_API_KEY_2", "demo-key-2")
	t.Setenv("EXAMPLE_DATABASE_URL", "demo-database-url")
	script := `printf '%s/%s/%s' "$EXAMPLE_API_KEY_2" "$EXAMPLE_DATABASE_URL" "$EXAMPLE_API_KEY_LOCAL"`
	result := runScript(t, Runner{Timeout: time.Minute}, script)
	if result.Output != "[REDACTED]/[REDACTED]/[REDACTED]" {
		t.Fatal("sensitive values leaked")
	}
}
