#!/usr/bin/env bash
# Regression tests for the SSH management menu (../3m-ui).
#
# Every case below reproduces a real defect found by running the menu against
# an isolated fake root: no system service is touched, systemctl/firewall-cmd
# and acme.sh are stubs that only record their arguments.
#
# Usage: scripts/tests/test_menu.sh
set -u

here=$(cd "$(dirname "$0")" && pwd)
target=$here/../3m-ui
[ -f "$target" ] || { echo "cannot find $target"; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

root=$work/root
mkdir -p "$root/etc/3m-ui" "$root/usr/local/lib/3m-ui" \
         "$root/run/systemd/system" "$root/var/lib/3m-ui" "$work/bin" "$work/home"

cfg=$root/etc/3m-ui/config.yaml
export HOME=$work/home
export THREE_M_UI_ROOT=$root
export THREE_M_UI_DATA_DIR=$root/var/lib/3m-ui
export THREE_M_UI_LANG=en
export PATH=$work/bin:$PATH
export SVC_LOG=$work/svc.log
export FW_LOG=$work/fw.log
export ACME_HOME=$work/acme-home
export ACME_LOG=$work/acme.log

mk_stub() { # mk_stub PATH BODY...
    path=$1
    shift
    { printf '#!/bin/sh\n'; printf '%s\n' "$@"; } > "$path"
    chmod +x "$path"
}

mk_stub "$work/bin/systemctl" \
    'printf "systemctl %s\n" "$*" >> "$SVC_LOG"' \
    'case "$1" in is-active) exit 0 ;; esac' \
    'exit 0'
mk_stub "$work/bin/firewall-cmd" \
    'printf "firewall-cmd %s\n" "$*" >> "$FW_LOG"' \
    'exit 0'
mkdir -p "$ACME_HOME"
mk_stub "$ACME_HOME/acme.sh" \
    'printf "%s\n" "$*" >> "$ACME_LOG"' \
    'exit 0'

# Load everything above the command dispatch: pure function definitions.
dispatch=$(awk '/^main\(\) \{/ { print NR; exit }' "$target")
[ -n "$dispatch" ] || { echo "cannot locate command dispatch"; exit 1; }
lib=$work/lib.sh
sed -n "1,$((dispatch - 1))p" "$target" > "$lib"
# shellcheck disable=SC1090
. "$lib"
set +e   # the library enables errexit; tests assert on non-zero exits

pass=0
fail=0
ok() { printf 'PASS | %s\n' "$1"; pass=$((pass + 1)); }
no() { printf 'FAIL | %s\n' "$1"; printf '       %s\n' "$2"; fail=$((fail + 1)); }

reset_cfg() { # reset_cfg [BODY]
    if [ $# -gt 0 ]; then
        printf '%s\n' "$1" > "$cfg"
    else
        cat > "$cfg" <<'EOF'
server:
  port: 8080
  listen: "0.0.0.0"
  web_path: ""
  sub_path: ""
  sub_port: 0
EOF
    fi
}

echo "== 1. menu terminates on EOF and on q =="

# Call menu() directly (not the CLI entrypoint): CI runs as a non-root user,
# and the entrypoint refuses to start there. A subshell keeps menu's own
# `exit 0` from ending this test script.
out=$( ( menu ) < /dev/null 2>&1 )
rc=$?
lines=$(printf '%s\n' "$out" | wc -l | tr -d ' ')
if [ "$rc" -eq 0 ] && [ "$lines" -lt 100 ]; then
    ok "menu exits on EOF (rc=$rc, lines=$lines)"
else
    no "menu exits on EOF" "rc=$rc lines=$lines (124 = infinite loop)"
fi

out=$( printf 'q\n' | ( menu ) 2>&1 )
rc=$?
lines=$(printf '%s\n' "$out" | wc -l | tr -d ' ')
if [ "$rc" -eq 0 ] && [ "$lines" -lt 100 ]; then
    ok "menu exits on q (rc=$rc, lines=$lines)"
else
    no "menu exits on q" "rc=$rc lines=$lines"
fi

echo "== 2. failed config writes are not reported as success =="

reset_cfg 'listeners: []'
out=$(printf '2096\n' | change_port 2>&1)
rc=$?
if [ "$rc" -ne 0 ] && ! printf '%s' "$out" | grep -q 'Port changed' \
   && printf '%s' "$out" | grep -q 'No server: block'; then
    ok "change_port aborts when server: block is missing"
else
    no "change_port aborts when server: block is missing" "rc=$rc out=$out"
fi

reset_cfg 'listeners: []'
out=$(printf 'https://panel.example.com\ny\n' | set_public_url 2>&1)
if ! printf '%s' "$out" | grep -q 'public_url written'; then
    ok "set_public_url does not claim success on failure"
else
    no "set_public_url does not claim success on failure" "$out"
fi

echo "== 3. YAML quoting =="

reset_cfg
got=$(yaml_quote 'abc"def')
[ "$got" = '"abc\"def"' ] && ok "double quote is escaped" \
    || no "double quote is escaped" "got=$got"
got=$(yaml_quote 'a\b')
[ "$got" = '"a\\b"' ] && ok "backslash is escaped" \
    || no "backslash is escaped" "got=$got"
yaml_set 'web_path:' "$(yaml_quote 'abc"def')"
if grep -qF 'web_path: "abc\"def"' "$cfg"; then
    ok "escaped path written to config"
else
    no "escaped path written to config" "$(grep web_path "$cfg")"
fi

echo "== 4. sub_port range is enforced before writing anything =="

reset_cfg
before=$(cat "$cfg")
out=$(printf '\n\n99999\n\n' | set_panel_paths 2>&1)
rc=$?
if [ "$rc" -ne 0 ] && [ "$(cat "$cfg")" = "$before" ]; then
    ok "sub_port 99999 rejected, file untouched"
else
    no "sub_port 99999 rejected, file untouched" "rc=$rc cfg=$(cat "$cfg")"
fi

echo "== 5. firewalld opens 22 as advertised =="

reset_cfg
: > "$FW_LOG"
# Restrict PATH to a directory that only has awk and the firewall-cmd stub:
# on hosts where /usr/sbin/ufw exists the menu would otherwise take the ufw
# branch and the assertion would never exercise firewalld.
mkdir -p "$work/fwbin"
ln -sf "$(command -v awk)" "$work/fwbin/awk"
cp "$work/bin/firewall-cmd" "$work/fwbin/firewall-cmd"
saved_path=$PATH
PATH=$work/fwbin
printf 'y\n' | open_firewall >/dev/null 2>&1
PATH=$saved_path
if grep -q -- '--add-port=22/tcp' "$FW_LOG"; then
    ok "firewalld receives port 22"
else
    no "firewalld receives port 22" "$(cat "$FW_LOG")"
fi

echo "== 6. CA menu Back cancels issuance =="

reset_cfg
: > "$ACME_LOG"
out=$(printf '8\n' | acme_issue standalone example.com 2>&1)
rc=$?
if [ "$rc" -eq 0 ] && [ ! -s "$ACME_LOG" ] \
   && printf '%s' "$out" | grep -q 'Cancelled'; then
    ok "CA Back cancels without calling acme.sh"
else
    no "CA Back cancels without calling acme.sh" \
       "rc=$rc acme=$(cat "$ACME_LOG" 2>/dev/null) out=$out"
fi

echo "== 7. web_path / does not produce a double slash =="

reset_cfg 'server:
  port: 8080
  web_path: "/"'
out=$(show_access 2>&1)
if printf '%s' "$out" | grep -q '8080//'; then
    no "no double slash for web_path /" "$out"
else
    ok "no double slash for web_path /"
fi

echo
printf 'PASS=%d FAIL=%d\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
