#!/usr/bin/env python3
"""Deploy the Mahasigma frontend build bundle to the VPS over SSH/SFTP.

Reads VPS_* credentials from deployment/.env locally. Credentials are never
printed. The script only touches the frontend bundle directory and the
configured systemd service (default: mahasigma-web); it never touches the API
binary/service, database, or Caddy.
"""

from __future__ import annotations

import argparse
import gzip
import hashlib
import ipaddress
import re
import shlex
import sys
import tarfile
import tempfile
import time
from dataclasses import dataclass
from pathlib import Path
from typing import NoReturn

import paramiko

REPO_ROOT = Path(__file__).resolve().parent.parent

DEFAULT_ENV_FILE = REPO_ROOT / "deployment" / ".env"
DEFAULT_BUILD_DIR = REPO_ROOT / "apps" / "build"
DEFAULT_SERVICE = "mahasigma-web"
DEFAULT_HEALTH_URL = "http://172.17.0.1:3000/"
DEFAULT_REMOTE_APP_DIR = "/opt/mahasigma/apps"

REMOTE_TMP_DIR = "/root/mahasigma"
REMOTE_ARCHIVE = f"{REMOTE_TMP_DIR}/.mahasigma-fe-deploy.tar.gz"
REMOTE_MANIFEST = f"{REMOTE_TMP_DIR}/.mahasigma-fe-deploy.manifest.sha256"
REMOTE_MANIFEST_CHECK = f"{REMOTE_TMP_DIR}/.fe-manifest.remote"

REQUIRED_VPS_KEYS = ("VPS_HOST", "VPS_PORT", "VPS_USERNAME", "VPS_PASSWORD")

SERVICE_RE = re.compile(r"^[A-Za-z0-9_.@-]+$")
REMOTE_APP_DIR_RE = re.compile(r"^/[A-Za-z0-9_./-]+$")
HEX64_RE = re.compile(r"^[0-9a-f]{64}$")
DB_URL_RE = re.compile(r"postgres(?:ql)?://[^\s\"']+", re.IGNORECASE)


def log(message: str) -> None:
    print(f"[deploy-fe] {message}", flush=True)


def die(message: str, code: int = 1) -> NoReturn:
    print(f"[deploy-fe] ERROR: {message}", file=sys.stderr, flush=True)
    raise SystemExit(code)


def sanitize(text: str) -> str:
    return DB_URL_RE.sub("postgresql://[redacted]", text)


def q(value: str) -> str:
    return shlex.quote(value)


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


@dataclass(frozen=True)
class BuildBundle:
    archive_path: Path
    manifest_path: Path
    tree_hash: str
    archive_sha256: str
    file_count: int
    dir_count: int
    total_bytes: int


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def build_bundle(build_dir: Path, out_dir: Path) -> BuildBundle:
    if not build_dir.is_dir():
        die(f"build directory not found: {build_dir}")
    if not (build_dir / "index.js").is_file():
        die(f"invalid build directory (missing index.js): {build_dir}")
    if not (build_dir / "client").is_dir():
        die(f"invalid build directory (missing client/): {build_dir}")

    files = sorted(
        (p for p in build_dir.rglob("*") if p.is_file()),
        key=lambda p: ("./" + p.relative_to(build_dir).as_posix()).encode("utf-8"),
    )
    dirs = sorted(
        (p for p in build_dir.rglob("*") if p.is_dir()),
        key=lambda p: ("./" + p.relative_to(build_dir).as_posix()).encode("utf-8"),
    )
    if not files:
        die(f"build directory is empty: {build_dir}")

    entries: list[tuple[str, Path, int, str]] = []
    manifest_parts: list[str] = []
    total_bytes = 0
    for path in files:
        rel = "./" + path.relative_to(build_dir).as_posix()
        size = path.stat().st_size
        digest = sha256_file(path)
        entries.append((rel, path, size, digest))
        manifest_parts.append(f"{digest}  {rel}\n")
        total_bytes += size

    manifest_bytes = "".join(manifest_parts).encode("utf-8")
    tree_hash = hashlib.sha256(manifest_bytes).hexdigest()

    manifest_path = out_dir / "mahasigma-fe.manifest.sha256"
    manifest_path.write_bytes(manifest_bytes)

    archive_path = out_dir / "mahasigma-fe-build.tar.gz"
    with archive_path.open("wb") as raw:
        with gzip.GzipFile(filename="", mode="wb", fileobj=raw, compresslevel=6, mtime=0) as gz:
            with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tf:
                for directory in dirs:
                    rel = "./" + directory.relative_to(build_dir).as_posix()
                    info = tarfile.TarInfo(rel)
                    info.type = tarfile.DIRTYPE
                    info.mode = 0o755
                    info.mtime = 0
                    info.uid = 0
                    info.gid = 0
                    info.uname = "root"
                    info.gname = "root"
                    tf.addfile(info)
                for rel, path, size, _digest in entries:
                    info = tarfile.TarInfo(rel)
                    info.type = tarfile.REGTYPE
                    info.mode = 0o644
                    info.mtime = 0
                    info.uid = 0
                    info.gid = 0
                    info.uname = "root"
                    info.gname = "root"
                    info.size = size
                    with path.open("rb") as fh:
                        tf.addfile(info, fh)

    return BuildBundle(
        archive_path=archive_path,
        manifest_path=manifest_path,
        tree_hash=tree_hash,
        archive_sha256=sha256_file(archive_path),
        file_count=len(files),
        dir_count=len(dirs),
        total_bytes=total_bytes,
    )


def upload(sftp: paramiko.SFTPClient, bundle: BuildBundle) -> None:
    sftp.put(str(bundle.archive_path), REMOTE_ARCHIVE, confirm=True)
    sftp.chmod(REMOTE_ARCHIVE, 0o600)
    sftp.put(str(bundle.manifest_path), REMOTE_MANIFEST, confirm=True)
    sftp.chmod(REMOTE_MANIFEST, 0o600)


def wait_health(remote: Remote, health_url: str, attempts: int = 30, delay: float = 1.0) -> tuple[bool, str]:
    last = "endpoint not ready"
    quoted_url = q(health_url)
    for attempt in range(attempts):
        rc, out, err = remote.run(
            "curl -sS -o /dev/null -w '%{http_code}' --max-time 3 "
            f"-H 'Host: mahasigma.cloud' {quoted_url}",
            timeout=10,
        )
        code = out.strip()
        if rc == 0 and code == "200":
            return True, f"http {code} via {health_url}"
        last = f"curl_rc={rc} http={code or 'none'}"
        detail = sanitize((err or "").strip())[:120]
        if detail:
            last += f" ({detail})"
        if attempt + 1 < attempts:
            time.sleep(delay)
    return False, last


RENAME_EXCHANGE_SCRIPT = r"""
import ctypes
import os
import sys

left = sys.argv[1]
right = sys.argv[2]
libc = ctypes.CDLL(None, use_errno=True)
AT_FDCWD = -100
RENAME_EXCHANGE = 2
rc = libc.renameat2(AT_FDCWD, os.fsencode(left), AT_FDCWD, os.fsencode(right), RENAME_EXCHANGE)
if rc != 0:
    err = ctypes.get_errno()
    print(f"renameat2_exchange=failed errno={err} msg={os.strerror(err)}")
    raise SystemExit(1)
print("renameat2_exchange=ok")
"""

TREE_HASH_FN = 'tree_hash() { (cd "$1" && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum | sha256sum | awk \'{print $1}\'); }'


def exchange_paths(remote: Remote, left: str, right: str) -> tuple[bool, str]:
    rc, out, err = remote.run_python(
        RENAME_EXCHANGE_SCRIPT,
        [q(left), q(right)],
        timeout=60,
    )
    if rc != 0:
        return False, sanitize((err or out).strip())[:300]
    if "renameat2_exchange=ok" not in out:
        return False, "renameat2 did not report success"
    return True, ""


def restart_service(remote: Remote, service: str) -> tuple[bool, str]:
    quoted = q(service)
    script = f"""
set -euo pipefail
systemctl restart {quoted}
active=$(systemctl is-active {quoted} || true)
echo "active=$active"
test "$active" = "active"
"""
    rc, out, err = remote.run_script(script, timeout=120)
    if rc != 0:
        return False, sanitize((err or out).strip())[:300]
    return True, out.strip()


def rollback(
    remote: Remote,
    state: str,
    stage_dir: str,
    build_dir: str,
    prev_dir: str,
    service: str,
    health_url: str,
) -> bool:
    """Undo a completed exchange and restore the previous frontend bundle.

    state="exchanged": stage_dir holds the old bundle, build_dir holds the new
    one (not yet moved to prev_dir).
    state="moved": prev_dir holds the old bundle, build_dir holds the new one.
    """
    if state == "exchanged":
        left, right = stage_dir, build_dir
    elif state == "moved":
        left, right = build_dir, prev_dir
    else:
        log("rollback: no swap to undo")
        return False

    log("rollback: exchanging bundle back...")
    ok, detail = exchange_paths(remote, left, right)
    if not ok:
        log(f"rollback: exchange FAILED: {detail}")
        return False
    log("rollback: bundle exchanged back")

    restarted, detail = restart_service(remote, service)
    if not restarted:
        log(f"rollback: service restart FAILED: {detail}")
        return False

    healthy, detail = wait_health(remote, health_url, attempts=20, delay=1.0)
    if not healthy:
        log(f"rollback: health FAILED ({detail})")
        return False
    log(f"rollback: health restored ({detail})")

    if state == "moved":
        # prev_dir now holds the failed bundle; keep it out of the previous slot.
        rc, _out, _err = remote.run(f"rm -rf -- {q(prev_dir)}", timeout=60)
        if rc == 0:
            log("rollback: failed bundle removed")
    return True


def connect_client(creds: dict[str, str]) -> paramiko.SSHClient:
    host = creds["VPS_HOST"].strip()
    port = int(creds["VPS_PORT"])
    candidates = [host]
    try:
        ip = ipaddress.ip_address(host)
        if ip.version == 4:
            octets = [int(part) for part in host.split(".")]
            candidates.append(
                "64:ff9b::%x:%x" % ((octets[0] << 8) | octets[1], (octets[2] << 8) | octets[3])
            )
    except ValueError:
        pass

    last_exc: Exception | None = None
    for index, hostname in enumerate(candidates):
        client = paramiko.SSHClient()
        client.set_missing_host_key_policy(paramiko.AutoAddPolicy())
        try:
            client.connect(
                hostname=hostname,
                port=port,
                username=creds["VPS_USERNAME"],
                password=creds["VPS_PASSWORD"],
                look_for_keys=False,
                allow_agent=False,
                timeout=20,
                banner_timeout=20,
                auth_timeout=20,
            )
            if index > 0:
                log("connected via alternate route")
            return client
        except paramiko.AuthenticationException:
            client.close()
            die("SSH authentication failed")
        except Exception as exc:  # noqa: BLE001
            last_exc = exc
            try:
                client.close()
            except Exception:
                pass
    die(f"SSH connection failed ({type(last_exc).__name__})")


def main() -> int:
    parser = argparse.ArgumentParser(description="Deploy Mahasigma frontend bundle to the VPS")
    parser.add_argument("--env-file", default=str(DEFAULT_ENV_FILE))
    parser.add_argument("--build-dir", default=str(DEFAULT_BUILD_DIR))
    parser.add_argument("--service", default=DEFAULT_SERVICE)
    parser.add_argument("--health-url", default=DEFAULT_HEALTH_URL)
    parser.add_argument("--remote-app-dir", default=DEFAULT_REMOTE_APP_DIR)
    args = parser.parse_args()

    service = args.service.strip()
    if not SERVICE_RE.match(service):
        die(f"invalid service name: {service!r}")
    remote_app_dir = args.remote_app_dir.rstrip("/")
    if not remote_app_dir or not REMOTE_APP_DIR_RE.match(remote_app_dir) or "/../" in remote_app_dir or remote_app_dir.endswith("/.."):
        die(f"invalid remote app dir: {args.remote_app_dir!r}")
    health_url = args.health_url.strip()
    if not health_url.startswith(("http://", "https://")):
        die("health URL must start with http:// or https://")

    env_path = Path(args.env_file)
    build_dir = Path(args.build_dir)
    if not build_dir.is_absolute():
        build_dir = (Path.cwd() / build_dir).resolve()
    if not build_dir.is_dir():
        die(f"build directory not found: {build_dir}")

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

    remote_build_dir = f"{remote_app_dir}/build"
    stage_dir = ""
    prev_dir = ""
    swapped_state = "none"
    preserve_stage = False
    client: paramiko.SSHClient | None = None
    remote: Remote | None = None
    exit_code = 0

    try:
        with tempfile.TemporaryDirectory(prefix="mahasigma-fe-deploy-") as tmp:
            bundle = build_bundle(build_dir, Path(tmp))
            if not HEX64_RE.match(bundle.tree_hash):
                die("failed to compute deterministic tree hash")
            stage_dir = f"{remote_app_dir}/.build.staging-{bundle.tree_hash[:12]}"
            log(f"build: files={bundle.file_count} dirs={bundle.dir_count} bytes={bundle.total_bytes}")

            log("connecting to VPS over SSH...")
            client = connect_client(creds)
            log("connected")
            remote = Remote(client)

            with client.open_sftp() as sftp:
                upload(sftp, bundle)

            rc, out, err = remote.run_script(
                f"""
set -euo pipefail
test -f {q(REMOTE_ARCHIVE)}
test -f {q(REMOTE_MANIFEST)}
actual_archive=$(sha256sum {q(REMOTE_ARCHIVE)} | awk '{{print $1}}')
actual_manifest=$(sha256sum {q(REMOTE_MANIFEST)} | awk '{{print $1}}')
echo "archive_sha256=$actual_archive"
echo "manifest_sha256=$actual_manifest"
test "$actual_archive" = {q(bundle.archive_sha256)}
test "$actual_manifest" = {q(bundle.tree_hash)}
echo "upload_checksum=ok"
""",
                timeout=120,
            )
            if rc != 0 or "upload_checksum=ok" not in out:
                die("upload checksum verification failed: " + sanitize((err or out).strip())[:300])
            log("upload: ok")
            log(f"tree: {bundle.tree_hash}")

            rc, out, err = remote.run_script(
                f"""
set -euo pipefail
{TREE_HASH_FN}
apps={q(remote_app_dir)}
stage={q(stage_dir)}
build={q(remote_build_dir)}
archive={q(REMOTE_ARCHIVE)}
manifest={q(REMOTE_MANIFEST)}
remote_manifest={q(REMOTE_MANIFEST_CHECK)}
test -d "$apps"
test -d "$build"
if [ -e "$stage" ]; then
  echo "staging path already exists: $stage" >&2
  exit 3
fi
install -d -m 755 -o mahasigma -g mahasigma "$stage"
tar -xzf "$archive" -C "$stage" --no-same-owner
chown -R mahasigma:mahasigma "$stage"
find "$stage" -type d -exec chmod 755 {{}} +
find "$stage" -type f -exec chmod 644 {{}} +
(cd "$stage" && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum) > "$remote_manifest"
remote_manifest_sha=$(sha256sum "$remote_manifest" | awk '{{print $1}}')
echo "remote_manifest_sha256=$remote_manifest_sha"
test "$remote_manifest_sha" = {q(bundle.tree_hash)}
cmp "$remote_manifest" "$manifest"
rm -f "$remote_manifest"
old_hash=$(tree_hash "$build")
new_hash=$(tree_hash "$stage")
echo "old_tree_hash=$old_hash"
echo "new_tree_hash=$new_hash"
test "$new_hash" = {q(bundle.tree_hash)}
""",
                timeout=300,
            )
            if rc != 0:
                die("staging/verification failed: " + sanitize((err or out).strip())[:400])
            old_hash = ""
            new_hash = ""
            for line in out.splitlines():
                if line.startswith("old_tree_hash="):
                    old_hash = line.split("=", 1)[1].strip()
                elif line.startswith("new_tree_hash="):
                    new_hash = line.split("=", 1)[1].strip()
            if not HEX64_RE.match(old_hash) or not HEX64_RE.match(new_hash):
                die("could not compute old/new tree hashes on server")
            if new_hash != bundle.tree_hash:
                die("staged bundle tree hash mismatch")
            log("staging: ok")
            log(f"old_tree: {old_hash}")

            prev_dir = f"{remote_app_dir}/.build.previous-{old_hash[:12]}"

            ok, detail = exchange_paths(remote, stage_dir, remote_build_dir)
            if not ok:
                die(f"atomic bundle swap failed: {detail}")
            swapped_state = "exchanged"

            rc, out, err = remote.run_script(
                f"""
set -euo pipefail
{TREE_HASH_FN}
build={q(remote_build_dir)}
stage={q(stage_dir)}
test "$(tree_hash "$build")" = {q(bundle.tree_hash)}
test "$(tree_hash "$stage")" = {q(old_hash)}
echo "post_swap=ok"
""",
                timeout=180,
            )
            if rc != 0:
                log("swap verification FAILED")
                log(sanitize((err or out).strip())[:400])
                restored = rollback(
                    remote, swapped_state, stage_dir, remote_build_dir, prev_dir, service, health_url
                )
                if restored:
                    swapped_state = "rolled_back"
                else:
                    preserve_stage = True
                    log(f"rollback incomplete; old bundle remains at {stage_dir}")
                return 1

            rc, out, err = remote.run_script(
                f"""
set -euo pipefail
build={q(remote_build_dir)}
stage={q(stage_dir)}
prev={q(prev_dir)}
test -d "$build"
test -d "$stage"
if [ -e "$prev" ]; then
  rm -rf -- "$prev"
fi
mv -- "$stage" "$prev"
echo "previous=$prev"
""",
                timeout=120,
            )
            if rc != 0:
                log("moving old bundle to previous slot FAILED")
                log(sanitize((err or out).strip())[:400])
                restored = rollback(
                    remote, swapped_state, stage_dir, remote_build_dir, prev_dir, service, health_url
                )
                if restored:
                    swapped_state = "rolled_back"
                else:
                    preserve_stage = True
                    log(f"rollback incomplete; old bundle remains at {stage_dir}")
                return 1
            swapped_state = "moved"

            rc, out, err = remote.run_script(
                f"""
set -euo pipefail
{TREE_HASH_FN}
build={q(remote_build_dir)}
prev={q(prev_dir)}
test "$(tree_hash "$build")" = {q(bundle.tree_hash)}
test "$(tree_hash "$prev")" = {q(old_hash)}
echo "post_move=ok"
""",
                timeout=180,
            )
            if rc != 0:
                log("post-swap tree verification FAILED")
                log(sanitize((err or out).strip())[:400])
                restored = rollback(
                    remote, swapped_state, stage_dir, remote_build_dir, prev_dir, service, health_url
                )
                if restored:
                    swapped_state = "rolled_back"
                else:
                    preserve_stage = True
                return 1

            log("swap: ok")

            restarted, detail = restart_service(remote, service)
            if not restarted:
                log(f"restart FAILED: {detail}")
                restored = rollback(
                    remote, swapped_state, stage_dir, remote_build_dir, prev_dir, service, health_url
                )
                if restored:
                    swapped_state = "rolled_back"
                else:
                    preserve_stage = True
                    log(f"rollback incomplete; old bundle remains at {prev_dir}")
                return 1
            log("restart: ok")

            healthy, detail = wait_health(remote, health_url, attempts=30, delay=1.0)
            if not healthy:
                log(f"healthcheck FAILED ({detail})")
                restored = rollback(
                    remote, swapped_state, stage_dir, remote_build_dir, prev_dir, service, health_url
                )
                if restored:
                    swapped_state = "rolled_back"
                else:
                    preserve_stage = True
                    log(f"rollback incomplete; previous bundle: {prev_dir}")
                return 1
            log("healthcheck: ok")
            log(f"previous: {prev_dir}")
            log(f"service: {service}")
            exit_code = 0
    except paramiko.AuthenticationException:
        die("SSH authentication failed")
    except (paramiko.SSHException, OSError) as exc:
        die(f"SSH/SFTP error ({type(exc).__name__})")
    except KeyboardInterrupt:
        log("interrupted")
        exit_code = 130
    finally:
        if remote is not None:
            cleanup = [f"rm -f -- {q(REMOTE_ARCHIVE)} {q(REMOTE_MANIFEST)} {q(REMOTE_MANIFEST_CHECK)}"]
            if stage_dir and not preserve_stage:
                cleanup.append(f"if [ -d {q(stage_dir)} ]; then rm -rf -- {q(stage_dir)}; fi")
            try:
                remote.run("; ".join(cleanup), timeout=120)
            except Exception:
                pass
        if client is not None:
            try:
                client.close()
            except Exception:
                pass
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
