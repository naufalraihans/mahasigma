#!/usr/bin/env python3
"""Deploy the Mahasigma API binary to the VPS over SSH/SFTP.

Reads VPS_* credentials from deployment/.env locally. Credentials and api.env
values are never printed.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
import time
from pathlib import Path
from typing import NoReturn

import paramiko

REPO_ROOT = Path(__file__).resolve().parent.parent

REMOTE_TMP_BIN = "/root/mahasigma/.mahasigma-api.new"
REMOTE_TMP_UNIT = "/root/mahasigma/.mahasigma-api.service.new"
REMOTE_BIN = "/usr/local/bin/mahasigma-api"
REMOTE_PREV = "/usr/local/bin/mahasigma-api.prev"
REMOTE_UNIT = "/etc/systemd/system/mahasigma-api.service"
REMOTE_ENV = "/root/mahasigma/api.env"
HEALTH_URLS = (
    "http://172.17.0.1:8080/healthz",
    "http://127.0.0.1:8080/healthz",
)

REQUIRED_VPS_KEYS = ("VPS_HOST", "VPS_PORT", "VPS_USERNAME", "VPS_PASSWORD")

DB_URL_RE = re.compile(r"postgres(?:ql)?://[^\s\"']+", re.IGNORECASE)


def log(message: str) -> None:
    print(f"[deploy] {message}", flush=True)


def die(message: str, code: int = 1) -> NoReturn:
    print(f"[deploy] ERROR: {message}", file=sys.stderr, flush=True)
    raise SystemExit(code)


def sanitize(text: str) -> str:
    return DB_URL_RE.sub("postgresql://[redacted]", text)


def load_env_file(path: Path) -> dict[str, str]:
    if not path.is_file():
        die(f"env file not found: {path}")
    values: dict[str, str] = {}
    for raw in path.read_text(encoding="utf-8-sig").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("export "):
            line = line[7:].lstrip()
        if "=" not in line:
            continue
        key, value = line.split("=", 1)
        key = key.strip()
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in ("'", '"'):
            value = value[1:-1]
        values[key] = value
    return values


class Remote:
    def __init__(self, client: paramiko.SSHClient) -> None:
        self.client = client

    def run(self, command: str, timeout: int = 180) -> tuple[int, str, str]:
        stdin, stdout, stderr = self.client.exec_command(command, timeout=timeout, get_pty=False)
        _ = stdin
        out = stdout.read().decode("utf-8", "replace")
        err = stderr.read().decode("utf-8", "replace")
        rc = stdout.channel.recv_exit_status()
        return rc, out, err

    def run_script(self, script: str, timeout: int = 180) -> tuple[int, str, str]:
        stdin, stdout, stderr = self.client.exec_command("bash -s", timeout=timeout, get_pty=False)
        stdin.write(script)
        stdin.flush()
        stdin.channel.shutdown_write()
        out = stdout.read().decode("utf-8", "replace")
        err = stderr.read().decode("utf-8", "replace")
        rc = stdout.channel.recv_exit_status()
        return rc, out, err

    def run_python(self, script: str, args: list[str], timeout: int = 60) -> tuple[int, str, str]:
        command = "python3 - " + " ".join(args)
        stdin, stdout, stderr = self.client.exec_command(command, timeout=timeout, get_pty=False)
        stdin.write(script)
        stdin.flush()
        stdin.channel.shutdown_write()
        out = stdout.read().decode("utf-8", "replace")
        err = stderr.read().decode("utf-8", "replace")
        rc = stdout.channel.recv_exit_status()
        return rc, out, err


def upload_file(sftp: paramiko.SFTPClient, local_path: Path, remote_path: str, mode: int) -> None:
    sftp.put(str(local_path), remote_path, confirm=True)
    sftp.chmod(remote_path, mode)


def wait_health(remote: Remote, attempts: int = 20, delay: float = 1.0) -> tuple[bool, str]:
    last = "endpoint not ready"
    for attempt in range(attempts):
        for url in HEALTH_URLS:
            rc, out, _err = remote.run(f"curl -fsS --max-time 2 {url}", timeout=10)
            if rc != 0 or not out.strip():
                continue
            try:
                data = json.loads(out)
            except json.JSONDecodeError:
                last = f"{url}: invalid JSON response"
                continue
            status = data.get("status")
            db = data.get("db")
            if status == "ok" and db == "ok":
                return True, f"status={status} db={db} via {url}"
            last = f"{url}: status={status} db={db}"
        if attempt + 1 < attempts:
            time.sleep(delay)
    return False, last


PATCH_ENV_SCRIPT = r"""
import os
import sys

path = "/root/mahasigma/api.env"
if not os.path.isfile(path):
    print("api.env missing", file=sys.stderr)
    sys.exit(2)

with open(path, "rb") as fh:
    raw = fh.read()
text = raw.decode("utf-8")

has_upload_dir = False
for line in text.splitlines():
    stripped = line.strip()
    if not stripped or stripped.startswith("#"):
        continue
    if stripped.startswith("export "):
        stripped = stripped[7:].lstrip()
    if "=" in stripped and stripped.split("=", 1)[0].strip() == "UPLOAD_DIR":
        has_upload_dir = True
        break

if has_upload_dir:
    os.chmod(path, 0o600)
    print("UPLOAD_DIR already present")
    sys.exit(0)

st = os.stat(path)
data = raw
if data and not data.endswith(b"\n"):
    data += b"\n"
data += b"UPLOAD_DIR=/srv/uploads\n"

tmp = path + ".tmp"
fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
try:
    with os.fdopen(fd, "wb") as fh:
        fh.write(data)
        fh.flush()
        os.fsync(fh.fileno())
    os.chmod(tmp, 0o600)
    try:
        os.chown(tmp, st.st_uid, st.st_gid)
    except PermissionError:
        pass
    os.replace(tmp, path)
    os.chmod(path, 0o600)
finally:
    if os.path.exists(tmp):
        os.unlink(tmp)
print("UPLOAD_DIR added")
"""

SETUP_SCRIPT = r"""
set -euo pipefail

if ! getent group mahasigma >/dev/null; then
  groupadd --system mahasigma
  echo "group=created"
else
  echo "group=exists"
fi

if ! id -u mahasigma >/dev/null 2>&1; then
  useradd --system --gid mahasigma --home-dir /srv --no-create-home --shell /usr/sbin/nologin mahasigma
  echo "user=created"
else
  echo "user=exists"
fi

mkdir -p /srv/uploads
chown mahasigma:mahasigma /srv/uploads
chmod 755 /srv/uploads
echo "uploads_dir=ready"
"""

INSTALL_BINARY_SCRIPT = r"""
set -euo pipefail
test -f /root/mahasigma/.mahasigma-api.new
chmod 755 /root/mahasigma/.mahasigma-api.new

backup=absent
if [ -f /usr/local/bin/mahasigma-api ]; then
  cp -f /usr/local/bin/mahasigma-api /usr/local/bin/.mahasigma-api.prev.new
  chmod 755 /usr/local/bin/.mahasigma-api.prev.new
  mv -f /usr/local/bin/.mahasigma-api.prev.new /usr/local/bin/mahasigma-api.prev
  backup=created
fi

install -m 755 -o root -g root /root/mahasigma/.mahasigma-api.new /usr/local/bin/.mahasigma-api.new
mv -f /usr/local/bin/.mahasigma-api.new /usr/local/bin/mahasigma-api
rm -f /root/mahasigma/.mahasigma-api.new
echo "binary=installed"
echo "backup=$backup"
"""

INSTALL_UNIT_SCRIPT = r"""
set -euo pipefail
test -f /root/mahasigma/.mahasigma-api.service.new
install -m 644 -o root -g root /root/mahasigma/.mahasigma-api.service.new /etc/systemd/system/.mahasigma-api.service.new
if [ -f /etc/systemd/system/mahasigma-api.service ] && cmp -s /etc/systemd/system/.mahasigma-api.service.new /etc/systemd/system/mahasigma-api.service; then
  rm -f /etc/systemd/system/.mahasigma-api.service.new
  echo "unit=unchanged"
else
  mv -f /etc/systemd/system/.mahasigma-api.service.new /etc/systemd/system/mahasigma-api.service
  echo "unit=updated"
fi
rm -f /root/mahasigma/.mahasigma-api.service.new
"""

MIGRATE_SCRIPT = r"""
set -e
test -f /root/mahasigma/api.env
set -a
. /root/mahasigma/api.env
set +a
exec /usr/local/bin/mahasigma-api migrate up
"""

SYSTEMD_SCRIPT = r"""
set -e
systemctl daemon-reload
systemctl enable mahasigma-api >/dev/null
systemctl restart mahasigma-api
echo "systemd=restarted"
"""

ROLLBACK_SCRIPT = r"""
set -e
test -f /usr/local/bin/mahasigma-api.prev
cp -f /usr/local/bin/mahasigma-api.prev /usr/local/bin/.mahasigma-api.rollback
chmod 755 /usr/local/bin/.mahasigma-api.rollback
mv -f /usr/local/bin/.mahasigma-api.rollback /usr/local/bin/mahasigma-api
systemctl restart mahasigma-api
echo "rollback=binary-restored"
"""

CLEANUP_COMMAND = (
    "rm -f /root/mahasigma/.mahasigma-api.new "
    "/root/mahasigma/.mahasigma-api.service.new "
    "/usr/local/bin/.mahasigma-api.new "
    "/usr/local/bin/.mahasigma-api.prev.new "
    "/usr/local/bin/.mahasigma-api.rollback "
    "/etc/systemd/system/.mahasigma-api.service.new"
)


def restore_previous_binary(remote: Remote, restart: bool) -> bool:
    script = ROLLBACK_SCRIPT
    if not restart:
        script = r"""
set -e
test -f /usr/local/bin/mahasigma-api.prev
cp -f /usr/local/bin/mahasigma-api.prev /usr/local/bin/.mahasigma-api.rollback
chmod 755 /usr/local/bin/.mahasigma-api.rollback
mv -f /usr/local/bin/.mahasigma-api.rollback /usr/local/bin/mahasigma-api
echo "rollback=binary-restored"
"""
    rc, out, err = remote.run_script(script)
    if rc != 0:
        log(f"rollback failed: {sanitize((err or out).strip()[:300])}")
        return False
    log("rollback: previous binary restored")
    if restart:
        ok, detail = wait_health(remote, attempts=15, delay=1.0)
        if ok:
            log(f"rollback health: {detail}")
        else:
            log(f"rollback health: FAILED ({detail})")
    return True


def main() -> int:
    parser = argparse.ArgumentParser(description="Deploy Mahasigma API to the VPS")
    parser.add_argument("--env-file", default=str(REPO_ROOT / "deployment" / ".env"))
    parser.add_argument("--binary", default=str(REPO_ROOT / "dist" / "mahasigma-api-linux-amd64"))
    parser.add_argument("--unit", default=str(REPO_ROOT / "deployment" / "mahasigma-api.service"))
    args = parser.parse_args()

    env_path = Path(args.env_file)
    binary_path = Path(args.binary)
    unit_path = Path(args.unit)

    if not binary_path.is_file():
        die(f"binary not found: {binary_path}")
    with binary_path.open("rb") as fh:
        if fh.read(4) != b"\x7fELF":
            die("binary is not a Linux ELF executable; run `make build-linux` first")
    if not unit_path.is_file():
        die(f"unit template not found: {unit_path}")

    creds = load_env_file(env_path)
    missing = [key for key in REQUIRED_VPS_KEYS if not creds.get(key, "").strip()]
    if missing:
        die("missing required keys in env file: " + ", ".join(missing))
    try:
        port = int(creds["VPS_PORT"])
        if not 1 <= port <= 65535:
            raise ValueError
    except ValueError:
        die("VPS_PORT must be a valid TCP port")

    client = paramiko.SSHClient()
    client.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    remote: Remote | None = None
    try:
        log("connecting to VPS over SSH...")
        client.connect(
            hostname=creds["VPS_HOST"],
            port=port,
            username=creds["VPS_USERNAME"],
            password=creds["VPS_PASSWORD"],
            look_for_keys=False,
            allow_agent=False,
            timeout=20,
            banner_timeout=20,
            auth_timeout=20,
        )
        log("connected")
        remote = Remote(client)

        with client.open_sftp() as sftp:
            upload_file(sftp, binary_path, REMOTE_TMP_BIN, 0o755)
            upload_file(sftp, unit_path, REMOTE_TMP_UNIT, 0o644)
        log("uploaded binary and unit template")

        rc, out, err = remote.run_script(SETUP_SCRIPT)
        if rc != 0:
            die("server preparation failed: " + sanitize((err or out).strip()[:400]))
        log("service user/group and /srv/uploads ready")

        rc, out, err = remote.run_python(PATCH_ENV_SCRIPT, [])
        if rc != 0:
            die("api.env update failed: " + sanitize((err or out).strip()[:300]))
        log("api.env: " + "UPLOAD_DIR " + ("added" if "added" in out else "already present"))

        rc, out, err = remote.run_script(INSTALL_UNIT_SCRIPT)
        if rc != 0:
            die("systemd unit install failed: " + sanitize((err or out).strip()[:400]))
        log("unit: " + ("updated" if "unit=updated" in out else "unchanged"))

        rc, out, err = remote.run_script(INSTALL_BINARY_SCRIPT)
        if rc != 0:
            die("binary install failed: " + sanitize((err or out).strip()[:400]))
        backup_created = "backup=created" in out
        log("binary installed" + (" (previous binary backed up)" if backup_created else ""))

        log("running database migrations...")
        rc, out, err = remote.run_script(MIGRATE_SCRIPT, timeout=300)
        if rc != 0:
            detail = sanitize((out + "\n" + err).strip())
            tail = "\n".join(detail.splitlines()[-8:])
            log("migration FAILED")
            if tail:
                print(tail, file=sys.stderr, flush=True)
            if backup_created:
                restore_previous_binary(remote, restart=False)
            return 1
        log("migrations: ok")

        rc, out, err = remote.run_script(SYSTEMD_SCRIPT)
        if rc != 0:
            detail = sanitize((err or out).strip()[:400])
            log(f"systemd restart FAILED: {detail}")
            if backup_created:
                restore_previous_binary(remote, restart=True)
            return 1
        log("systemd: daemon-reload, enable, restart ok")

        ok, detail = wait_health(remote, attempts=20, delay=1.0)
        if not ok:
            log(f"healthcheck FAILED ({detail})")
            if backup_created:
                restore_previous_binary(remote, restart=True)
            else:
                log("no previous binary available for rollback")
            return 1
        log(f"healthcheck: ok ({detail})")
        return 0
    except paramiko.AuthenticationException:
        die("SSH authentication failed")
    except (paramiko.SSHException, OSError) as exc:
        die(f"SSH/SFTP error ({type(exc).__name__})")
    except KeyboardInterrupt:
        log("interrupted")
        return 130
    finally:
        if remote is not None:
            try:
                remote.run(CLEANUP_COMMAND, timeout=30)
            except Exception:
                pass
        client.close()


if __name__ == "__main__":
    raise SystemExit(main())
