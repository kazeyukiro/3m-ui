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

echo "== 8. locale autodetection recognises English =="

got=$(LC_ALL= LC_MESSAGES= LANG=en_US.UTF-8 detect_lang)
[ "$got" = en ] && ok "detect_lang en_US.UTF-8 -> en" || no "detect_lang en_US.UTF-8 -> en" "got=$got"

got=$(LC_ALL=en_US.UTF-8 LC_MESSAGES= LANG=zh_CN.UTF-8 detect_lang)
[ "$got" = en ] && ok "LC_ALL takes precedence" || no "LC_ALL takes precedence" "got=$got"

got=$(LC_ALL= LC_MESSAGES= LANG=zh_CN.UTF-8 detect_lang)
[ "$got" = zh ] && ok "detect_lang zh_CN.UTF-8 -> zh" || no "detect_lang zh_CN.UTF-8 -> zh" "got=$got"

got=$(env THREE_M_UI_LANG=auto LC_ALL= LC_MESSAGES= LANG=en_US.UTF-8 bash -c ". \"$lib\" >/dev/null 2>&1; printf '%s' \"\$LANG_CODE\"")
[ "$got" = en ] && ok "lang_init auto + LANG=en_US.UTF-8 -> en" \
    || no "lang_init auto + LANG=en_US.UTF-8 -> en" "got=$got"

out=$(env THREE_M_UI_LANG=auto LC_ALL= LC_MESSAGES= LANG=en_US.UTF-8 bash -c ". \"$lib\" >/dev/null 2>&1; lang_cmd auto" 2>&1)
if printf '%s' "$out" | grep -q 'Current language: en (auto)'; then
    ok "lang auto reports en"
else
    no "lang auto reports en" "$out"
fi

echo "== 9. version/status keep build info printed on stderr =="

cat > "$APP_BIN" <<'EOS'
#!/bin/sh
case "$1" in
    --version) printf '3m-ui test-1\ngit commit: abcdef123456\nbuild time: 2026-01-02\n' >&2 ;;
    panel-info) exit 1 ;;
    healthcheck) exit 1 ;;
esac
exit 0
EOS
chmod +x "$APP_BIN"
out=$(version 2>&1)
if printf '%s' "$out" | grep -q 'git commit: abcdef123456' \
   && printf '%s' "$out" | grep -q 'build time: 2026-01-02'; then
    ok "version includes stderr build info"
else
    no "version includes stderr build info" "$out"
fi
out=$(status 2>&1)
if printf '%s' "$out" | grep -q 'git commit: abcdef123456'; then
    ok "status includes build info"
else
    no "status includes build info" "$out"
fi

echo "== 10. HTTPS listeners are shown and port editing is refused =="

cat > "$APP_BIN" <<'EOS'
#!/bin/sh
case "$1" in
    panel-info)
        printf 'port=8080\nlisten=\nssl_enabled=true\nlisten_http=:80\nlisten_tls=:443\ndomain=panel.example.com\n'
        ;;
    healthcheck) exit 0 ;;
esac
exit 0
EOS
chmod +x "$APP_BIN"
reset_cfg
out=$(show_access 2>&1)
if printf '%s' "$out" | grep -q 'HTTPS listener: :443' \
   && printf '%s' "$out" | grep -q 'ACME/HTTP listener: :80' \
   && printf '%s' "$out" | grep -q 'https://panel.example.com/' \
   && ! printf '%s' "$out" | grep -q 'http://<IP>:8080'; then
    ok "show_access reports SSL listeners and HTTPS URL"
else
    no "show_access reports SSL listeners and HTTPS URL" "$out"
fi

before=$(cat "$cfg")
out=$(printf '18080\n' | change_port 2>&1)
rc=$?
if [ "$rc" -ne 0 ] && [ "$(cat "$cfg")" = "$before" ] \
   && printf '%s' "$out" | grep -q 'SSL is enabled' \
   && ! printf '%s' "$out" | grep -q 'Port changed'; then
    ok "change_port refuses to edit fallback port while SSL is on"
else
    no "change_port refuses to edit fallback port while SSL is on" "rc=$rc out=$out"
fi

cat > "$APP_BIN" <<'EOS'
#!/bin/sh
case "$1" in
    panel-info)
        printf 'port=8080\nlisten=\nssl_enabled=true\nlisten_http=:8081\nlisten_tls=:8443\ndomain=panel.example.com\n'
        ;;
    healthcheck) exit 0 ;;
esac
exit 0
EOS
chmod +x "$APP_BIN"
out=$(show_access 2>&1)
if printf '%s' "$out" | grep -q 'https://panel.example.com:8443/'; then
    ok "show_access honours a custom HTTPS port"
else
    no "show_access honours a custom HTTPS port" "$out"
fi

echo "== 11. certificate lookup/display does not require acme.sh =="

mkdir -p "$root/etc/3m-ui/certs" "$work/no-acme"
openssl req -x509 -newkey rsa:2048 -nodes \
    -keyout "$root/etc/3m-ui/certs/example.com.key" \
    -out "$root/etc/3m-ui/certs/example.com.crt" \
    -days 3650 -subj '/CN=example.com' >/dev/null 2>&1
out=$(printf 'example.com\n4\n' | ACME_HOME=$work/no-acme acme_cert_info 2>&1)
if printf '%s' "$out" | grep -qi 'certificate' \
   && printf '%s' "$out" | grep -qi 'example.com' \
   && ! printf '%s' "$out" | grep -qi 'acme.sh not found'; then
    ok "acme_cert_info reads a deployed cert without acme.sh"
else
    no "acme_cert_info reads a deployed cert without acme.sh" "$out"
fi

out=$(printf 'missing.example.com\n' | ACME_HOME=$work/no-acme acme_cert_info 2>&1)
if printf '%s' "$out" | grep -q 'certificate found for this domain' \
   && ! printf '%s' "$out" | grep -q 'menu 2 or 3'; then
    ok "missing certificate message no longer points to the current menu item"
else
    no "missing certificate message no longer points to the current menu item" "$out"
fi

echo "== 12. acme.sh install/update interaction =="

out=$(printf '3\n' | ACME_HOME=$work/no-acme acme_install '' 2>&1)
if printf '%s' "$out" | grep -q 'Cancelled' \
   && ! printf '%s' "$out" | grep -q 'Installing acme.sh'; then
    ok "cancelling install source does not claim installation started"
else
    no "cancelling install source does not claim installation started" "$out"
fi

: > "$ACME_LOG"
out=$(printf '1\n' | ssl_cert_menu 2>&1)
if printf '%s' "$out" | grep -q -- '--upgrade' 2>/dev/null || grep -q -- '--upgrade' "$ACME_LOG"; then
    if printf '%s' "$out" | grep -q 'Email (optional)'; then
        no "installed acme.sh upgrade does not ask for email" "$out"
    else
        ok "installed acme.sh upgrade does not ask for email"
    fi
else
    no "installed acme.sh upgrade does not ask for email" "out=$out log=$(cat "$ACME_LOG" 2>/dev/null)"
fi

echo "== 13. menu prompts for update operations =="

cat > "$root/usr/local/lib/3m-ui/update.sh" <<'EOS'
#!/bin/sh
printf '%s\n' "$*" >> "$UPD_LOG"
exit 0
EOS
chmod +x "$root/usr/local/lib/3m-ui/update.sh"
export UPD_LOG=$work/upd.log
: > "$UPD_LOG"
out=$(printf 'n\n' | update_latest 2>&1)
if printf '%s' "$out" | grep -q 'Cancelled' && [ ! -s "$UPD_LOG" ]; then
    ok "menu 2 update asks for confirmation"
else
    no "menu 2 update asks for confirmation" "out=$out log=$(cat "$UPD_LOG" 2>/dev/null)"
fi
out=$(printf 'y\n' | update_latest 2>&1)
if [ -s "$UPD_LOG" ] && [ "$(wc -l < "$UPD_LOG" | tr -d ' ')" -eq 1 ]; then
    ok "menu 2 update proceeds after confirmation"
else
    no "menu 2 update proceeds after confirmation" "out=$out log=$(cat "$UPD_LOG" 2>/dev/null)"
fi
: > "$UPD_LOG"
out=$(printf '1.2.3\nn\n' | update_to_version 2>&1)
if printf '%s' "$out" | grep -q 'Cancelled' && [ ! -s "$UPD_LOG" ]; then
    ok "menu 3 version update asks for confirmation"
else
    no "menu 3 version update asks for confirmation" "out=$out log=$(cat "$UPD_LOG" 2>/dev/null)"
fi
out=$(printf '1.2.3\ny\n' | update_to_version 2>&1)
if grep -q '^v1.2.3$' "$UPD_LOG"; then
    ok "menu 3 version update proceeds after confirmation"
else
    no "menu 3 version update proceeds after confirmation" "out=$out log=$(cat "$UPD_LOG" 2>/dev/null)"
fi
rm -f "$root/usr/local/lib/3m-ui/update.sh" "$UPD_LOG"

echo "== 14. service menu reports success and failure =="

out=$(service_menu_action start 2>&1)
if printf '%s' "$out" | grep -q 'Service started'; then
    ok "start reports success"
else
    no "start reports success" "$out"
fi
mkdir -p "$work/failbin"
cat > "$work/failbin/systemctl" <<'EOS'
#!/bin/sh
exit 1
EOS
chmod +x "$work/failbin/systemctl"
saved_path=$PATH
PATH=$work/failbin:$PATH
out=$(service_menu_action restart 2>&1)
rc=$?
PATH=$saved_path
if [ "$rc" -ne 0 ] && printf '%s' "$out" | grep -q 'Failed to restart'; then
    ok "restart reports failure"
else
    no "restart reports failure" "rc=$rc out=$out"
fi

echo "== 15. public_url and listen input validation =="

reset_cfg
before=$(cat "$cfg")
out=$(printf 'not-a-url\n' | set_public_url 2>&1)
rc=$?
if [ "$rc" -ne 0 ] && [ "$(cat "$cfg")" = "$before" ] \
   && printf '%s' "$out" | grep -q 'Invalid public_url'; then
    ok "invalid public_url rejected before writing"
else
    no "invalid public_url rejected before writing" "rc=$rc out=$out"
fi
out=$(printf 'https://panel.example.com\nn\n' | set_public_url 2>&1)
if grep -qF 'public_url: "https://panel.example.com"' "$cfg"; then
    ok "valid public_url written"
else
    no "valid public_url written" "out=$out cfg=$(cat "$cfg")"
fi

reset_cfg
before=$(cat "$cfg")
out=$(printf '\n\n\n1.2.3.4:80\n' | set_panel_paths 2>&1)
rc=$?
if [ "$rc" -ne 0 ] && [ "$(cat "$cfg")" = "$before" ] \
   && printf '%s' "$out" | grep -q 'Invalid listen address'; then
    ok "listen with a port is rejected before writing"
else
    no "listen with a port is rejected before writing" "rc=$rc out=$out"
fi
out=$(printf '\n\n\n::\nn\n' | set_panel_paths 2>&1)
if grep -qF 'listen: "::"' "$cfg"; then
    ok "valid IPv6 listen written"
else
    no "valid IPv6 listen written" "out=$out cfg=$(cat "$cfg")"
fi

echo "== 16. Geo wording matches the panel UI =="

LANG_CODE=zh
out=$(update_geo 2>&1)
if printf '%s' "$out" | grep -q '反代与 Geo' && ! printf '%s' "$out" | grep -q '网络与 Geo'; then
    ok "Chinese Geo wording matches UI"
else
    no "Chinese Geo wording matches UI" "$out"
fi
zh_menu=$(t m_geo)
LANG_CODE=en
out=$(update_geo 2>&1)
if printf '%s' "$out" | grep -q 'Proxy & Geo' && ! printf '%s' "$out" | grep -q 'Network & Geo'; then
    ok "English Geo wording matches UI"
else
    no "English Geo wording matches UI" "$out"
fi
en_menu=$(t m_geo)
if [ "$zh_menu" = 'Geo 更新说明' ] && [ "$en_menu" = 'Geo update info' ]; then
    ok "Geo menu label describes the information view"
else
    no "Geo menu label describes the information view" "zh=$zh_menu en=$en_menu"
fi
LANG_CODE=en

echo
printf 'PASS=%d FAIL=%d\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
