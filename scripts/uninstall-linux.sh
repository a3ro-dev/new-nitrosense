#!/usr/bin/env bash
set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "Please run as root (e.g. sudo $0)" >&2
  exit 1
fi

rm -f /etc/modprobe.d/acer-wmi.conf \
      /etc/udev/rules.d/99-nitrosense.rules \
      /usr/local/bin/nitro \
      /usr/local/bin/nitro-app \
      /usr/local/bin/nitro-tray \
      /usr/local/share/applications/nitro.desktop \
      /usr/local/share/icons/hicolor/256x256/apps/nitro.png

udevadm control --reload-rules || true
modprobe -r acer_wmi 2>/dev/null || true
modprobe acer_wmi 2>/dev/null || true

echo "==> Uninstalled Nitro Linux integration and restored default acer_wmi."
