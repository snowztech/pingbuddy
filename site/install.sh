#!/bin/sh
# Served at pingbuddy.snowztech.com/install.sh, which keeps the install line short.
# The real script lives next to the code it installs, and this only fetches it.
# DOMAIN and PINGBUDDY_VERSION pass through to it.
set -eu
curl -fsSL https://raw.githubusercontent.com/snowztech/pingbuddy/main/install.sh | sh
