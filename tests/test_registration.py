import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import tomllib
import unittest


ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "register_codex_async_tasks.py"
SECTION = "codex_async_tasks"


class RegistrationTests(unittest.TestCase):
    def setUp(self):
        workspace = tempfile.TemporaryDirectory()
        self.addCleanup(workspace.cleanup)
        self.workspace = Path(workspace.name).resolve()
        self.home = self.workspace / "Codex Home"
        self.binary = self.home / "bin" / "codex-async-tasks"
        self.binary.parent.mkdir(parents=True)
        self.binary.touch(mode=0o700)
        self.config = self.home / "config.toml"

    def register(self, *options):
        return self.run_registration("--codex-home", str(self.home), *options)

    def run_registration(self, *options, codex_home=""):
        environment = {**os.environ, "HOME": str(self.workspace), "CODEX_HOME": str(codex_home)}
        return subprocess.run(
            [sys.executable, SCRIPT, *options], cwd=ROOT, env=environment,
            capture_output=True, text=True, timeout=10,
        )

    def test_preview_and_apply_preserve_existing_settings_and_create_private_backup(self):
        original = b'# Keep this comment.\n[mcp_servers.other]\ncommand = "private-fixture"'
        self.config.write_bytes(original)
        preview = self.register()
        self.assertEqual(preview.returncode, 0, preview.stderr)
        self.assertIn("[mcp_servers.codex_async_tasks]", preview.stdout)
        self.assertNotIn("private-fixture", preview.stdout + preview.stderr)
        self.assertEqual(self.config.read_bytes(), original)
        self.assertEqual(list(self.home.glob("config.toml.backup-*")), [])

        result = self.register("--apply")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(self.config.read_bytes().startswith(original))
        self.assert_registration()
        backup, = self.home.glob("config.toml.backup-*")
        self.assertIn(str(backup), result.stdout)
        self.assertEqual(backup.read_bytes(), original)
        self.assertEqual(stat.S_IMODE(backup.stat().st_mode), 0o600)
        self.assertEqual(self.register("--apply").stdout.strip(), "No changes.")
        self.assertEqual(list(self.home.glob("config.toml.backup-*")), [backup])

    def test_apply_to_new_home_uses_codex_home_without_creating_backup(self):
        result = self.run_registration("--apply", codex_home=self.home)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assert_registration()
        self.assertEqual(list(self.home.glob("config.toml.backup-*")), [])

    def test_preview_of_default_home_does_not_create_any_files(self):
        result = self.run_registration()
        default_home = self.workspace / ".codex"
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(str(default_home / "config.toml"), result.stdout)
        self.assertIn(str(default_home / "bin" / "codex-async-tasks"), result.stdout)
        self.assertFalse(default_home.exists())

    def test_conflicts_leave_existing_configuration_untouched(self):
        configurations = (
            '[mcp_servers.codex_async_tasks]\ncommand = "private-fixture"',
            'mcp_servers = "private-fixture"',
            'mcp_servers = { other = "private-fixture"',
        )
        for original in configurations:
            with self.subTest(original=original):
                self.config.write_text(original)
                result = self.register("--apply")
                self.assertNotEqual(result.returncode, 0)
                self.assertNotIn("private-fixture", result.stdout + result.stderr)
                self.assertEqual(self.config.read_text(), original)
        self.assertEqual(list(self.home.glob("config.toml.backup-*")), [])

    def test_apply_requires_an_executable_even_for_existing_registration(self):
        self.binary.chmod(0o600)
        self.assertEqual(self.register().returncode, 0)
        self.assertNotEqual(self.register("--apply").returncode, 0)
        self.assertFalse(self.config.exists())

        self.binary.chmod(0o700)
        self.assertEqual(self.register("--apply").returncode, 0)
        installed = self.config.read_bytes()
        self.binary.unlink()
        self.assertNotEqual(self.register("--apply").returncode, 0)
        self.assertEqual(self.config.read_bytes(), installed)

    def test_existing_registration_rejects_incompatible_settings(self):
        self.assertEqual(self.register("--apply").returncode, 0)
        installed = self.config.read_text()
        for incompatible in (
            installed + 'args = ["--socket=/tmp/private-fixture.sock"]\n',
            installed + 'enabled = false\n',
            installed.replace(', "CODEX_ASYNC_TASKS_CLI"', ''),
        ):
            self.config.write_text(incompatible)
            result = self.register("--apply")
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn("private-fixture", result.stdout + result.stderr)
            self.assertEqual(self.config.read_text(), incompatible)

        self.config.write_text(installed + 'args = ["--timeout", "1h"]\n')
        self.assertEqual(self.register("--apply").stdout.strip(), "No changes.")

    def test_wrapper_registration_requires_the_same_function_on_reinstall(self):
        options = ("--codex-zsh-function", "approved-wrapper", "--apply")
        self.assertNotEqual(self.register("--codex-zsh-function", "bad;name", "--apply").returncode, 0)
        self.assertFalse(self.config.exists())
        self.assertEqual(self.register(*options).returncode, 0)
        installed = self.config.read_bytes()
        server = tomllib.loads(installed.decode())["mcp_servers"][SECTION]
        self.assertEqual(server["args"], list(options[:2]))
        self.assertEqual(self.register(*options).stdout.strip(), "No changes.")
        self.assertNotEqual(self.register("--codex-zsh-function", "other", "--apply").returncode, 0)
        self.assertEqual(self.config.read_bytes(), installed)

    def test_inline_server_table_preserves_other_servers(self):
        self.config.write_text('mcp_servers = { other = { command = "private-fixture" } }\n')
        result = self.register("--apply")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("private-fixture", result.stdout + result.stderr)
        servers = tomllib.loads(self.config.read_text())["mcp_servers"]
        self.assertEqual(servers["other"], {"command": "private-fixture"})
        self.assert_registration()

    def test_existing_and_dangling_config_links_stay_untouched(self):
        target = self.workspace / "target.toml"
        original = b'# Outside the Codex home.\n'
        target.write_bytes(original)
        self.config.symlink_to(target)
        result = self.register("--apply")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("symbolic link", result.stderr)
        self.assertTrue(self.config.is_symlink())
        self.assertEqual(target.read_bytes(), original)

        target.unlink()
        self.assertNotEqual(self.register("--apply").returncode, 0)
        self.assertTrue(self.config.is_symlink())
        self.assertFalse(target.exists())
        self.assertEqual(list(self.home.glob("config.toml.backup-*")), [])

    def assert_registration(self):
        server = tomllib.loads(self.config.read_text())["mcp_servers"][SECTION]
        self.assertEqual(server["command"], str(self.binary))
        self.assertEqual(server["env_vars"], ["CODEX_HOME", "CODEX_SQLITE_HOME", "CODEX_ASYNC_TASKS_CLI"])
