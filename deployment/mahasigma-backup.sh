#!/usr/bin/env bash
# Mahasigma PostgreSQL daily backup (local VPS dump only).
# Scope: pg_dump database "mahasigma" from container mahasigma-db into
# /root/mahasigma/backups/postgres, with daily + weekly retention.
# Uploads/R2 sync is not configured and intentionally not handled here.
set -euo pipefail
umask 077

export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
export LC_ALL=C

CONTAINER="mahasigma-db"
DB_USER="mahasigma"
DB_NAME="mahasigma"
BACKUP_ROOT="/root/mahasigma/backups/postgres"
DAILY_DIR="${BACKUP_ROOT}"
WEEKLY_DIR="${BACKUP_ROOT}/weekly"
KEEP_DAILY=7
KEEP_WEEKLY=4

log() {
  printf '[%s] %s\n' "$(TZ=Asia/Jakarta date '+%Y-%m-%d %H:%M:%S WIB')" "$*"
}

die() {
  printf '[%s] ERROR: %s\n' "$(TZ=Asia/Jakarta date '+%Y-%m-%d %H:%M:%S WIB')" "$*" >&2
  exit 1
}

tmp_file=""
weekly_tmp=""

cleanup() {
  if [[ -n "${tmp_file}" && -f "${tmp_file}" ]]; then
    rm -f -- "${tmp_file}"
  fi
  if [[ -n "${weekly_tmp}" && -f "${weekly_tmp}" ]]; then
    rm -f -- "${weekly_tmp}"
  fi
}
trap cleanup EXIT

# Refuse to run unless the database container is running and healthy.
state="$(docker inspect --format '{{.State.Status}}' "${CONTAINER}" 2>/dev/null || true)"
health="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "${CONTAINER}" 2>/dev/null || true)"
if [[ "${state}" != "running" || "${health}" != "healthy" ]]; then
  die "container ${CONTAINER} not running/healthy (state=${state:-unknown}, health=${health:-unknown})"
fi

mkdir -p -- "${DAILY_DIR}" "${WEEKLY_DIR}"
chmod 700 -- "${DAILY_DIR}" "${WEEKLY_DIR}"

timestamp="$(TZ=Asia/Jakarta date '+%Y-%m-%d-%H%M')"
final_file="${DAILY_DIR}/mahasigma-${timestamp}.dump"

tmp_file="$(mktemp "${DAILY_DIR}/.mahasigma-${timestamp}.dump.tmp.XXXXXX")"
chmod 600 -- "${tmp_file}"

if ! docker exec "${CONTAINER}" pg_dump -U "${DB_USER}" -d "${DB_NAME}" -Fc > "${tmp_file}"; then
  die "pg_dump failed"
fi
if [[ ! -s "${tmp_file}" ]]; then
  die "pg_dump produced an empty file"
fi

if ! docker exec -i "${CONTAINER}" pg_restore --list < "${tmp_file}" > /dev/null; then
  die "pg_restore --list validation failed"
fi

chmod 600 -- "${tmp_file}"
mv -f -- "${tmp_file}" "${final_file}"
tmp_file=""
chmod 600 -- "${final_file}"

size_bytes="$(stat -c '%s' -- "${final_file}")"
log "backup ok: $(basename -- "${final_file}") size=${size_bytes} bytes"

# Daily retention: only exact mahasigma-YYYY-MM-DD-HHMM.dump names directly in
# DAILY_DIR. Manual dumps (e.g. mahasigma-pre-cleanup-*.dump) and weekly/ are
# not matched and are left untouched.
shopt -s nullglob
daily_names=()
for path in "${DAILY_DIR}"/mahasigma-[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]-[0-9][0-9][0-9][0-9].dump; do
  [[ -f "${path}" ]] || continue
  daily_names+=("${path##*/}")
done
if (( ${#daily_names[@]} > KEEP_DAILY )); then
  mapfile -t daily_sorted < <(printf '%s\n' "${daily_names[@]}" | sort -r)
  for ((i = KEEP_DAILY; i < ${#daily_sorted[@]}; i++)); do
    prune_path="${DAILY_DIR}/${daily_sorted[i]}"
    rm -f -- "${prune_path}"
    log "pruned daily: ${daily_sorted[i]}"
  done
fi

# Weekly retention: every Sunday WIB, copy today's dump into weekly/ and keep
# the 4 newest weekly files matching the same exact pattern.
weekday="$(TZ=Asia/Jakarta date '+%u')"
if [[ "${weekday}" == "7" ]]; then
  weekly_final="${WEEKLY_DIR}/$(basename -- "${final_file}")"
  weekly_tmp="$(mktemp "${WEEKLY_DIR}/.mahasigma-${timestamp}.dump.tmp.XXXXXX")"
  cp -f -- "${final_file}" "${weekly_tmp}"
  chmod 600 -- "${weekly_tmp}"
  mv -f -- "${weekly_tmp}" "${weekly_final}"
  weekly_tmp=""
  chmod 600 -- "${weekly_final}"
  log "weekly copy ok: $(basename -- "${weekly_final}")"

  weekly_names=()
  for path in "${WEEKLY_DIR}"/mahasigma-[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]-[0-9][0-9][0-9][0-9].dump; do
    [[ -f "${path}" ]] || continue
    weekly_names+=("${path##*/}")
  done
  if (( ${#weekly_names[@]} > KEEP_WEEKLY )); then
    mapfile -t weekly_sorted < <(printf '%s\n' "${weekly_names[@]}" | sort -r)
    for ((i = KEEP_WEEKLY; i < ${#weekly_sorted[@]}; i++)); do
      prune_path="${WEEKLY_DIR}/${weekly_sorted[i]}"
      rm -f -- "${prune_path}"
      log "pruned weekly: ${weekly_sorted[i]}"
    done
  fi
fi

log "done"
