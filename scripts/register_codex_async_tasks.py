"""Preview or register the Codex Async Tasks MCP server for one Codex home."""

import argparse
import errno
import fcntl
import os
from pathlib import Path
import re
import stat
import sys
import tempfile
import tomllib

import tomlkit
from tomlkit.exceptions import TOMLKitError
from tomlkit.items import InlineTable


SERVER_NAME = "codex_async_tasks"
ENV_VARS = ("CODEX_HOME", "CODEX_SQLITE_HOME", "CODEX_ASYNC_TASKS_CLI")


class Conflict(Exception):
    """A configuration conflict that requires manual review."""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true", help="Write the registration after previewing it.")
    parser.add_argument("--codex-home", type=Path, default=Path(os.getenv("CODEX_HOME") or "~/.codex"))
    parser.add_argument("--codex-zsh-function", metavar="NAME")
    args = parser.parse_args()
    if args.codex_zsh_function is not None and not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_-]*", args.codex_zsh_function):
        parser.error("Expected a zsh function name")
    home = Path(os.path.abspath(args.codex_home.expanduser()))
    binary = home / "bin" / "codex-async-tasks"
    reject_symlinks(home, binary.parent, binary)

    config = home / "config.toml"
    original = read_config(config)
    registration = {"command": str(binary), "env_vars": list(ENV_VARS)}
    if args.codex_zsh_function:
        registration["args"] = ["--codex-zsh-function", args.codex_zsh_function]
    updated, block = prepare_registration(original or b"", registration)
    if block:
        print(config)
        print("\n".join("+" + line for line in block.splitlines()))
    if args.apply and (not binary.is_file() or not os.access(binary, os.X_OK)):
        raise Conflict(f"Install the executable first at {binary}")
    if not block:
        print("No changes.")
    elif args.apply:
        apply_registration(config, original, updated)
        print("Registered Codex Async Tasks.")


def reject_symlinks(*paths):
    for path in paths:
        if path.is_symlink():
            raise Conflict(f"Refusing to use a symbolic link at {path}")


def read_config(path):
    try:
        descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        return None
    except OSError as error:
        if error.errno == errno.ELOOP:
            raise Conflict(f"Refusing to use a symbolic link at {path}") from error
        raise
    with os.fdopen(descriptor, "rb") as config:
        if not stat.S_ISREG(os.fstat(config.fileno()).st_mode):
            raise Conflict("Expected config.toml to be a regular file")
        return config.read()


def prepare_registration(original, registration):
    settings = parse_config(original)
    servers = settings.get("mcp_servers", {})
    if not isinstance(servers, dict):
        raise Conflict("Expected an mcp_servers table")
    if SERVER_NAME in servers:
        validate_registration(servers[SERVER_NAME], registration)
        return original, ""

    block = tomlkit.dumps({"mcp_servers": {SERVER_NAME: registration}})
    updated = append_registration(original, block, registration)
    expected = {**settings, "mcp_servers": {**servers, SERVER_NAME: registration}}
    if parse_config(updated) != expected:
        raise Conflict(f"Unexpected change outside mcp_servers.{SERVER_NAME}")
    return updated, block


def parse_config(content):
    try:
        return tomllib.loads(content.decode("utf-8"))
    except (tomllib.TOMLDecodeError, UnicodeDecodeError) as error:
        raise Conflict("Invalid Codex TOML configuration") from error


def validate_registration(server, registration):
    if not isinstance(server, dict) or server.get("command") != registration["command"]:
        raise Conflict(f"Existing mcp_servers.{SERVER_NAME} uses a different executable")
    if server.get("enabled", True) is not True:
        raise Conflict(f"Existing mcp_servers.{SERVER_NAME} is disabled")
    names = server.get("env_vars", [])
    if not isinstance(names, list) or not all(name in names for name in ENV_VARS):
        raise Conflict(f"Review env_vars for mcp_servers.{SERVER_NAME} before registering")
    arguments = server.get("args", [])
    expected = registration.get("args", [])
    if not isinstance(arguments, list) or arguments[:len(expected)] != expected:
        raise Conflict("Review the configured Codex launcher before registering")
    remaining = arguments[len(expected):]
    if remaining and not valid_timeout(remaining):
        raise Conflict(f"Review args for mcp_servers.{SERVER_NAME} before registering")


def valid_timeout(arguments):
    match arguments:
        case ["-timeout" | "--timeout", str(value)]:
            return bool(value)
        case [str(option)]:
            flag, _, value = option.partition("=")
            return flag in ("-timeout", "--timeout") and bool(value)
        case _:
            return False


def append_registration(original, block, registration):
    try:
        document = tomlkit.parse(original.decode("utf-8"))
        servers = document.get("mcp_servers")
        if isinstance(servers, InlineTable):
            server = tomlkit.inline_table()
            server.update(registration)
            servers[SERVER_NAME] = server
            return tomlkit.dumps(document).encode("utf-8")
        return original + (b"\n" if original else b"") + block.encode("utf-8")
    except (TOMLKitError, ValueError) as error:
        raise Conflict("Cannot safely edit the Codex configuration") from error


def apply_registration(config, original, updated):
    directory = os.open(config.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(directory, fcntl.LOCK_EX)
        replace_config(config, original, updated)
    finally:
        os.close(directory)


def replace_config(config, original, updated):
    if read_config(config) != original:
        raise Conflict("config.toml changed during registration. Review it and try again.")
    replacement = write_private_copy(config.parent, ".config.toml.", updated)
    try:
        if original is None:
            os.link(replacement, config, follow_symlinks=False)
        else:
            backup = write_private_copy(config.parent, "config.toml.backup-", original)
            print(f"Backup for manual recovery: {backup}")
            if read_config(config) != original:
                raise Conflict("config.toml changed during registration. Review it and try again.")
            os.replace(replacement, config)
    finally:
        replacement.unlink(missing_ok=True)


def write_private_copy(directory, prefix, content):
    descriptor, name = tempfile.mkstemp(dir=directory, prefix=prefix)
    path = Path(name)
    try:
        with os.fdopen(descriptor, "wb") as copy:
            os.fchmod(copy.fileno(), 0o600)
            copy.write(content)
            copy.flush()
            os.fsync(copy.fileno())
    except OSError:
        path.unlink(missing_ok=True)
        raise
    return path


if __name__ == "__main__":
    try:
        main()
    except (Conflict, OSError) as error:
        sys.exit(f"Error: {error}")
