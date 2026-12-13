#!/usr/bin/env bash
set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "Please run as root (e.g. sudo $0)" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GROUP="${SUDO_USER_GROUP:-wheel}"
if ! getent group "$GROUP" >/dev/null 2>&1; then
  GROUP="video"
fi

echo "==> Configuring acer_wmi module parameters (/etc/modprobe.d/acer-wmi.conf)"
cat >/etc/modprobe.d/acer-wmi.conf <<'EOF'
# Enable Acer Predator/Nitro v4 WMI platform_profile, hwmon sensors, and fan PWM control.
options acer_wmi predator_v4=1 force_caps=0x1C26
EOF

echo "==> Installing udev rules (/etc/udev/rules.d/99-nitrosense.rules) for group '$GROUP'"
cat >/etc/udev/rules.d/99-nitrosense.rules <<EOF
ACTION=="add|change", SUBSYSTEM=="hwmon", ATTR{name}=="acer", RUN+="/bin/sh -c 'chgrp $GROUP /sys%p/pwm1 /sys%p/pwm1_enable /sys%p/pwm2 /sys%p/pwm2_enable 2>/dev/null || true; chmod 0664 /sys%p/pwm1 /sys%p/pwm1_enable /sys%p/pwm2 /sys%p/pwm2_enable 2>/dev/null || true'"
ACTION=="add|change", SUBSYSTEM=="platform-profile", ATTR{name}=="acer-wmi", RUN+="/bin/sh -c 'chgrp $GROUP /sys%p/profile /sys/firmware/acpi/platform_profile 2>/dev/null || true; chmod 0664 /sys%p/profile /sys/firmware/acpi/platform_profile 2>/dev/null || true'"
EOF

echo "==> Reloading acer_wmi and udev rules"
udevadm control --reload-rules
modprobe -r acer_wmi 2>/dev/null || true
modprobe acer_wmi predator_v4=1 force_caps=0x1C26
udevadm trigger --subsystem-match=hwmon --subsystem-match=platform-profile || true

# Install binaries if present next to this script (from CI dist archive).
for bin in nitro nitro-app nitro-tray; do
  if [[ -f "$SCRIPT_DIR/$bin" ]]; then
    install -Dm755 "$SCRIPT_DIR/$bin" "/usr/local/bin/$bin"
    echo "==> Installed /usr/local/bin/$bin"
  fi
done

if [[ -f "$SCRIPT_DIR/icon-256.png" ]]; then
  install -Dm644 "$SCRIPT_DIR/icon-256.png" /usr/local/share/icons/hicolor/256x256/apps/nitro.png
fi

if [[ -f /usr/local/bin/nitro-app ]]; then
  install -Dm644 /dev/stdin /usr/local/share/applications/nitro.desktop <<'EOF'
[Desktop Entry]
Type=Application
Name=Nitro
Comment=Fan control, thermals and dGPU monitor for Acer Nitro
Exec=/usr/local/bin/nitro-app
Icon=nitro
Categories=System;Utility;
Terminal=false
EOF
fi

echo "==> Done. Verify with: nitro diagnose"
