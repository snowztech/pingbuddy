#!/bin/sh
# Installs or upgrades PingBuddy from the latest GitHub release:
#
#   curl -fsSL https://raw.githubusercontent.com/snowztech/pingbuddy/main/install.sh | sh
#
# On Linux with systemd it also runs PingBuddy as a service that starts on boot,
# and adds a helper so the dashboard's Update button can run this script.
# Run it again to upgrade. PINGBUDDY_VERSION=v1.2.3 picks a version.
#
# With a domain pointed at the server, PingBuddy handles HTTPS itself:
#
#   curl -fsSL https://raw.githubusercontent.com/snowztech/pingbuddy/main/install.sh | DOMAIN=pingbuddy.example.com sh
set -eu

repo=snowztech/pingbuddy
version=${PINGBUDDY_VERSION:-latest}
releases=${PINGBUDDY_RELEASES:-https://github.com/$repo/releases}
bin_dir=/usr/local/bin
data_dir=/var/lib/pingbuddy
env_file=/etc/pingbuddy/pingbuddy.env
domain=${DOMAIN:-}

say() { printf '%s\n' "$*"; }
fail() { printf 'pingbuddy: %s\n' "$*" >&2; exit 1; }

case $(uname -s) in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "no build for $(uname -s). Use Docker, see the README" ;;
esac
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "no build for $(uname -m). Use Docker, or build from source" ;;
esac
command -v curl >/dev/null || fail "curl is needed, install it first"

sudo=""
if [ "$(id -u)" -ne 0 ]; then
  command -v sudo >/dev/null || fail "run this as root, or install sudo"
  sudo=sudo
fi

if [ "$version" = latest ]; then url=$releases/latest/download; else url=$releases/download/$version; fi
name=pingbuddy-$os-$arch.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

say "Downloading PingBuddy for $os/$arch…"
curl -fsSL "$url/$name" -o "$tmp/$name" || fail "couldn't download $url/$name"
curl -fsSL "$url/checksums.txt" -o "$tmp/checksums.txt" || fail "couldn't download $url/checksums.txt"
(
  cd "$tmp"
  grep " $name\$" checksums.txt >want.txt
  if command -v sha256sum >/dev/null; then sha256sum -c want.txt; else shasum -a 256 -c want.txt; fi
) >/dev/null 2>&1 || fail "the download doesn't match its checksum, try again"
tar -xzf "$tmp/$name" -C "$tmp"
old=$("$bin_dir/pingbuddy" version 2>/dev/null || true)
# Kept to go back to if the new version doesn't start.
[ -z "$old" ] || cp "$bin_dir/pingbuddy" "$tmp/previous"
$sudo mkdir -p "$bin_dir"
$sudo install -m 755 "$tmp/pingbuddy" "$bin_dir/pingbuddy"
new=$("$bin_dir/pingbuddy" version)
if [ -z "$old" ]; then
  say "Installed PingBuddy $new to $bin_dir/pingbuddy"
elif [ "$old" = "$new" ]; then
  say "PingBuddy $new is already the latest"
else
  say "Updated PingBuddy from $old to $new. Your data and settings stay."
fi

if [ "$os" != linux ] || ! command -v systemctl >/dev/null || [ ! -d /run/systemd/system ]; then
  say ""
  say "Start it with:"
  say "  DATA_DIR=\$HOME/.pingbuddy pingbuddy"
  say "Then open http://localhost:8080 and create your account."
  exit 0
fi

# user_of prints what listens on a TCP port, or nothing when it's free.
user_of() {
  if command -v ss >/dev/null; then
    $sudo ss -Hltnp "sport = :$1" 2>/dev/null | sed -n 's/.*users:(("\([^"]*\)".*/\1/p' | head -n 1
  else
    rc=0
    curl -s -o /dev/null --connect-timeout 1 "http://127.0.0.1:$1/" || rc=$?
    [ "$rc" -eq 7 ] || echo "another program" # 7: nothing listens
  fi
}

# Stopped so the ports it holds don't look taken. It restarts below.
$sudo systemctl stop pingbuddy 2>/dev/null || true

# A server running other apps usually has a proxy on 80 and 443 already.
# PingBuddy can't share those ports, so it goes behind that proxy instead.
proxy=""
if [ -n "$domain" ]; then
  proxy=$(user_of 443)
  [ -n "$proxy" ] || proxy=$(user_of 80)
  [ "$proxy" = docker-proxy ] && proxy="a Docker container"
fi

id pingbuddy >/dev/null 2>&1 || $sudo useradd --system --home-dir "$data_dir" --shell /usr/sbin/nologin pingbuddy
$sudo install -d -o pingbuddy -g pingbuddy -m 750 "$data_dir"
if [ ! -f "$env_file" ]; then
  port=8080
  while [ -n "$(user_of $port)" ] && [ $port -lt 8099 ]; do port=$((port + 1)); done
  $sudo install -d -m 755 "$(dirname "$env_file")"
  # Same settings as .env.example, plus the two the service needs.
  $sudo tee "$env_file" >/dev/null <<EOF
# PingBuddy settings. Restart after a change: sudo systemctl restart pingbuddy
PORT=$port
DATA_DIR=$data_dir

# Your domain, pointed at this server. PingBuddy then serves HTTPS on 443
# with a free Let's Encrypt certificate, and PORT is no longer used.
# Leave it out when a proxy like Caddy or Traefik already does HTTPS.
# DOMAIN=pingbuddy.example.com

# Email, for email alerts and password reset codes. Optional, and easier from
# the dashboard, under Settings → Email. Set here, it wins over the dashboard.
# The easy way is Resend (https://resend.com):
# EMAIL_FROM=alerts@your-domain.com
# RESEND_API_KEY=re_your_api_key
#
# Or any SMTP server:
# SMTP_HOST=smtp.example.com
# SMTP_PORT=587
# SMTP_USERNAME=
# SMTP_PASSWORD=
EOF
  $sudo chown root:pingbuddy "$env_file"
  $sudo chmod 640 "$env_file"
fi
if [ -n "$domain" ] && [ -z "$proxy" ]; then
  # Drop any DOMAIN line, commented or not, and add the one asked for.
  $sudo sed -i '/^#\{0,1\} *DOMAIN=/d' "$env_file"
  printf 'DOMAIN=%s\n' "$domain" | $sudo tee -a "$env_file" >/dev/null
fi
if [ -n "$proxy" ]; then
  $sudo sed -i 's/^DOMAIN=/# DOMAIN=/' "$env_file"
fi

$sudo tee /etc/systemd/system/pingbuddy.service >/dev/null <<EOF
[Unit]
Description=PingBuddy
After=network-online.target
Wants=network-online.target

[Service]
User=pingbuddy
EnvironmentFile=$env_file
ExecStart=$bin_dir/pingbuddy
Restart=on-failure
# Lets it serve HTTPS on ports 80 and 443 without running as root.
AmbientCapabilities=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$data_dir

[Install]
WantedBy=multi-user.target
EOF
# The Update button in the dashboard leaves a file in the data folder. This
# helper sees it and runs this script as root, which the service can't do.
# The dashboard can only ask: what gets installed is the latest release, as
# by hand. When that goes wrong, the output goes in update-failed for the
# dashboard to show.
cat >"$tmp/update" <<EOF
#!/bin/sh
set -u
rm -f $data_dir/update-requested $data_dir/update-failed
script=\$(mktemp) out=\$(mktemp)
trap 'rm -f "\$script" "\$out"' EXIT
if ! curl -fsSL https://raw.githubusercontent.com/$repo/main/install.sh -o "\$script" 2>"\$out"; then
  echo "pingbuddy: couldn't download the update, check the server can reach GitHub" >>"\$out"
elif sh "\$script" >"\$out" 2>&1; then
  cat "\$out"
  exit 0
fi
cat "\$out"
install -o root -g pingbuddy -m 640 "\$out" $data_dir/update-failed
exit 1
EOF
# install puts a new file in place instead of writing into the old one, which
# matters when this script runs from the helper it replaces.
$sudo install -d -m 755 /usr/local/lib/pingbuddy
$sudo install -m 755 "$tmp/update" /usr/local/lib/pingbuddy/update
$sudo tee /etc/systemd/system/pingbuddy-update.service >/dev/null <<EOF
[Unit]
Description=Update PingBuddy, asked from its dashboard

[Service]
Type=oneshot
ExecStart=/usr/local/lib/pingbuddy/update
EOF
$sudo tee /etc/systemd/system/pingbuddy-update.path >/dev/null <<EOF
[Unit]
Description=Wait for an update request from the PingBuddy dashboard

[Path]
PathExists=$data_dir/update-requested

[Install]
WantedBy=multi-user.target
EOF

$sudo systemctl daemon-reload
$sudo systemctl enable pingbuddy >/dev/null 2>&1
$sudo systemctl enable --now pingbuddy-update.path >/dev/null 2>&1
started=$(date '+%Y-%m-%d %H:%M:%S')
$sudo systemctl reset-failed pingbuddy 2>/dev/null || true
$sudo systemctl restart pingbuddy || true

port=$($sudo sed -n 's/^PORT=//p' "$env_file")
[ -n "$proxy" ] || domain=$($sudo sed -n 's/^DOMAIN=//p' "$env_file" | tail -n 1)
host=$(hostname -I 2>/dev/null | awk '{print $1}')
address=http://${host:-your-server}:${port:-8080}
[ -n "$domain" ] && [ -z "$proxy" ] && address=https://$domain
# A fresh install logs a setup code, needed to create the first account. Each
# start makes a new one, so only read what this start logged.
code=""
for _ in 1 2 3 4 5 6 7 8 9 10; do
  code=$($sudo journalctl -u pingbuddy --no-pager --since "$started" 2>/dev/null | sed -n 's/.*setup code: \([A-Z0-9-]*\).*/\1/p' | tail -n 1)
  [ -n "$code" ] && break
  sleep 1
done
say ""
sleep 1
if ! $sudo systemctl is-active --quiet pingbuddy; then
  say "PingBuddy didn't start. The last lines of its log:"
  $sudo journalctl -u pingbuddy --no-pager -n 5 -o cat
  if [ -f "$tmp/previous" ] && [ "$old" != "$new" ]; then
    $sudo install -m 755 "$tmp/previous" "$bin_dir/pingbuddy"
    $sudo systemctl reset-failed pingbuddy 2>/dev/null || true
    $sudo systemctl restart pingbuddy || true
    fail "PingBuddy $new didn't start, so $old is back. Its log: journalctl -u pingbuddy"
  fi
  fail "PingBuddy didn't start. Its log: journalctl -u pingbuddy"
fi
if [ -n "$code" ]; then
  say "PingBuddy is running. Open $address and create your account"
  say "with this setup code: $code"
else
  say "PingBuddy is running at $address"
fi
say "  Settings: $env_file"
say "  Logs:     journalctl -u pingbuddy"
if [ -n "$proxy" ]; then
  say ""
  say "$domain needs one more step. Ports 80 and 443 are already used by"
  say "$proxy, likely the proxy for your other apps. Let it serve PingBuddy too."
  if [ "$proxy" = caddy ]; then
    say "Add this to your Caddyfile, then run: sudo systemctl reload caddy"
    say ""
    say "  $domain {"
    say "    reverse_proxy localhost:${port:-8080}"
    say "  }"
  else
    say "In it, send $domain to localhost:${port:-8080}. How:"
    say "  https://github.com/$repo#behind-a-proxy-you-already-run"
  fi
elif [ -z "$domain" ]; then
  say ""
  say "Got a domain? Point it at this server, then run the installer again with it, for HTTPS:"
  say "  curl -fsSL https://raw.githubusercontent.com/$repo/main/install.sh | DOMAIN=pingbuddy.example.com sh"
fi
