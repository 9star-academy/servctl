#!/usr/bin/env bash
# Run only on a disposable Linux systemd host; creates/removes uniquely named services.
set -euo pipefail
[[ $(id -u) == 0 && -d /run/systemd/system ]] || { echo 'Requires root on a systemd host.' >&2; exit 1; }
binary=$(readlink -f "${1:?Usage: test-systemd.sh /path/to/servctl}")
scratch=$(mktemp -d /tmp/servctl-smoke.XXXXXX)
name="servctl-smoke-$$"
bad="$name-bad"
foreign="$name-foreign"
foreign_alias="$foreign-alias"
foreign_unit="/etc/systemd/system/$foreign.service"
oneshot_template="$foreign-oneshot"
oneshot="$oneshot_template@fixture"
failed="$name-failed"
cleanup() {
  for service in "$name" "$bad" "$foreign" "$failed"; do
    systemctl disable --now "$service.service" >/dev/null 2>&1 || true
    rm -f "/etc/systemd/system/$service.service"
    systemctl reset-failed "$service.service" >/dev/null 2>&1 || true
  done
  systemctl stop "$oneshot.service" >/dev/null 2>&1 || true
  systemctl reset-failed "$oneshot.service" >/dev/null 2>&1 || true
  rm -f "/etc/systemd/system/$foreign_alias.service" "/etc/systemd/system/$oneshot_template@.service"
  systemctl daemon-reload
  rm -rf "$scratch"
}
trap cleanup EXIT
assert_list_row() {
  local unit="$1.service" current_memory pid=- memory_available=0
  "$binary" list > "$scratch/list"
  if [[ $2 == active ]]; then
    pid=$(systemctl show --property=MainPID --value "$unit")
    current_memory=$(systemctl show --property=MemoryCurrent --value "$unit")
    if [[ $current_memory =~ ^[0-9]+$ && $current_memory != 18446744073709551615 ]]; then
      memory_available=1
    fi
  fi
  if ! awk -v name="$1" -v state="$2" -v autostart="$3" -v expected_pid="$pid" \
    -v expected_restarts="${4:-}" -v user="$run_user" -v memory_available="$memory_available" '
    NR == 1 {
      $1 = $1
      header = ($0 == "NAME STATE AUTOSTART PID UPTIME RESTARTS USER MEM")
      next
    }
    $1 == name && $2 == state && $3 == autostart {
      if (state == "active") {
        process = ($4 == expected_pid && $4 ~ /^[1-9][0-9]*$/ && $5 ~ /^([0-9]+[dhms])+$/)
      } else {
        process = ($4 == "-" && $5 == "-")
      }
      restarts = ($6 ~ /^[0-9]+$/ && (expected_restarts == "" || $6 == expected_restarts))
      memory = ($8 ~ /^([0-9]+B|[0-9]+\.[0-9][KMGTPE]iB)(\/[1-9][0-9]*([KMGTPE]|%)?)?$/ || (memory_available == 0 && $8 == "-"))
      found = (NF == 8 && process && restarts && $7 == user && memory)
    }
    END { exit !(header && found) }
  ' "$scratch/list"; then
    cat "$scratch/list" >&2
    echo "Unexpected list header or row for $1 ($2, $3)" >&2
    exit 1
  fi
}
chmod 0755 "$scratch"
run_user=$(id -un 65534)
# Keep spaces (including a trailing space in an intermediate component), but
# avoid a trailing space in WorkingDirectory itself: systemd 255 strips it.
work="$scratch/app % \$ space /run"
mkdir -p "$work"
chown "$run_user" "$work"
program="$work/my % \$ executable"
env_file="$scratch/app.env"
printf 'FROM_ENV_FILE=hello-file\n' > "$env_file"
chmod 0600 "$env_file"
cat > "$program" <<'EOF'
#!/bin/sh
set -eu
id -un > identity
pwd > cwd
printf '%s\0' "$@" > args
printf '%s|%s\n' "${INLINE_ENV:-}" "${FROM_ENV_FILE:-}" > env_check
echo 'servctl smoke application started'
exec sleep 300
EOF
chmod 0755 "$program"
# shellcheck disable=SC2016 # The test must pass dollar expressions literally.
args=('' 'space here' '$HOME' '${HOME}' '%n' '"quoted"' '\backslash' ';' $'line\nbreak')
# Unsupported trailing-space directories must fail before publishing a unit.
if "$binary" install "$bad" --exec "$program" --workdir "${work%/run}" --user "$run_user"; then
  echo 'Accepted a working directory ending in a space' >&2; exit 1
fi
[[ ! -e /etc/systemd/system/$bad.service ]]
"$binary" install "$name" --exec "$program" --workdir "$work" --user "$run_user" \
  --env 'INLINE_ENV=hello inline' --env-file "$env_file" \
  --desc 'servctl smoke test' --memory-max 256M -- "${args[@]}"
systemctl is-active --quiet "$name.service"
systemctl is-enabled --quiet "$name.service"
assert_list_row "$name" active enabled 0
[[ $(cat "$work/identity") == "$run_user" ]]
[[ $(cat "$work/cwd") == "$work" ]]
[[ $(cat "$work/env_check") == 'hello inline|hello-file' ]]
printf '%s\0' "${args[@]}" > "$scratch/expected"
cmp "$scratch/expected" "$work/args"
"$binary" status "$name"
"$binary" show "$name" | grep -q 'Description=servctl smoke test'
"$binary" logs "$name" -n 20 --since '5 minutes ago'
"$binary" list --json | grep -q "\"name\": \"$name\""
if "$binary" install "$name" --exec "$program" --workdir "$work" --user "$run_user"; then
  echo 'Overwrote an existing unit' >&2; exit 1
fi
"$binary" install "$name" --replace --exec "$program" --workdir "$work" --user "$run_user" \
  --env 'INLINE_ENV=hello inline' --env-file "$env_file" \
  --desc 'servctl smoke replaced' --memory-max 256M -- "${args[@]}"
"$binary" show "$name" | grep -q 'Description=servctl smoke replaced'
# Crash recovery must change the process PID without a manual start.
old_pid=$(systemctl show --property=MainPID --value "$name.service")
systemctl kill --kill-who=main --signal=KILL "$name.service"
recovered=0
for _ in {1..15}; do
  new_pid=$(systemctl show --property=MainPID --value "$name.service")
  if [[ $new_pid != 0 && $new_pid != "$old_pid" ]] && systemctl is-active --quiet "$name.service"; then
    recovered=1; break
  fi
  sleep 1
done
[[ $recovered == 1 ]]
assert_list_row "$name" active enabled 1
"$binary" restart "$name"
"$binary" stop "$name"
if systemctl is-active --quiet "$name.service"; then exit 1; fi
assert_list_row "$name" inactive enabled
"$binary" disable "$name"
assert_list_row "$name" inactive disabled
"$binary" enable "$name"
"$binary" start "$name"
"$binary" uninstall "$name"
[[ ! -e /etc/systemd/system/$name.service && -f $program ]]
if systemctl is-enabled --quiet "$name.service"; then exit 1; fi

# A startup failure is not success and must not leave a boot-enabled unit.
if "$binary" install "$bad" --exec /bin/false --workdir "$scratch" --user "$run_user"; then
  echo 'Accepted failed startup' >&2; exit 1
fi
[[ ! -e /etc/systemd/system/$bad.service ]]
if systemctl is-enabled --quiet "$bad.service"; then exit 1; fi

# Operate an external service by name and read its journal through a systemd alias.
foreign_log="${scratch##*/} external service started"
cat > "$scratch/foreign.service" <<EOF
[Service]
ExecStart=/bin/sh -c 'echo $foreign_log; exec /bin/sleep 300'

[Install]
WantedBy=multi-user.target
Alias=$foreign_alias.service
EOF
cp "$scratch/foreign.service" "$foreign_unit"
cat > "/etc/systemd/system/$oneshot_template@.service" <<'EOF'
[Service]
Type=oneshot
ExecStart=/bin/true
EOF
systemctl enable "$foreign.service"
"$binary" start "$foreign"
systemctl is-active --quiet "$foreign.service"
"$binary" status "$foreign.service"
for _ in {1..20}; do
  "$binary" logs "$foreign_alias.service" > "$scratch/foreign.log"
  if grep -Fq "$foreign_log" "$scratch/foreign.log"; then break; fi
  sleep 0.25
done
grep -F "$foreign_log" "$scratch/foreign.log"
old_pid=$(systemctl show --property=MainPID --value "$foreign.service")
"$binary" restart "$foreign.service"
new_pid=$(systemctl show --property=MainPID --value "$foreign.service")
[[ $new_pid != 0 && $new_pid != "$old_pid" ]]
if "$binary" install "$foreign" --exec "$program" --workdir "$work" --user "$run_user"; then
  echo 'Overwrote an unmanaged service' >&2; exit 1
fi
if "$binary" uninstall "$foreign"; then echo 'Removed unmanaged service' >&2; exit 1; fi
cmp "$scratch/foreign.service" "$foreign_unit"
systemctl is-enabled --quiet "$foreign.service"
[[ $(systemctl show --property=MainPID --value "$foreign.service") == "$new_pid" ]]
"$binary" stop "$foreign_alias"
[[ $(systemctl show --property=ActiveState --value "$foreign.service") == inactive ]]
systemctl is-enabled --quiet "$foreign.service"

# A successful oneshot can be inactive immediately after either operation.
"$binary" start "$oneshot.service"
"$binary" restart "$oneshot"
[[ $(systemctl show --property=ActiveState --value "$oneshot.service") == inactive ]]

# Keep a servctl-created unit in failed state to verify list does not hide it.
"$binary" install "$failed" --exec /bin/sleep --workdir "$scratch" --user "$run_user" -- 300
"$binary" stop "$failed"
sed -i -e 's|^ExecStart=.*|ExecStart=:/bin/false|' -e 's/^Restart=on-failure$/Restart=no/' \
  "/etc/systemd/system/$failed.service"
systemctl daemon-reload
systemctl start "$failed.service" || true # Failure is expected; assert its actual state below.
for _ in {1..10}; do
  if [[ $(systemctl show --property=ActiveState --value "$failed.service") == failed ]]; then break; fi
  sleep 1
done
assert_list_row "$failed" failed enabled
# The captured list must exclude the foreign service and the uninstalled one.
if awk -v foreign="$foreign" -v removed="$name" \
  '$1 == foreign || $1 == removed { found = 1 } END { exit !found }' "$scratch/list"; then
  echo 'Listed an unmanaged or uninstalled service' >&2; exit 1
fi
"$binary" uninstall "$failed"
echo 'Systemd smoke tests passed (reboot not tested).'
