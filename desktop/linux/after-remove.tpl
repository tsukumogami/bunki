#!/bin/bash

# The deb's postrm: electron-builder 26.18.0's after-remove.tpl without its
# update-alternatives --remove, which linux/before-remove.sh runs in prerm
# while /opt/bunki/bunki still exists. Compare it with electron-builder's
# template when upgrading electron-builder.

# Without update-alternatives, the after-install script made a plain link.
if ! type update-alternatives >/dev/null 2>&1; then
    rm -f '/usr/bin/${executable}'
fi

APPARMOR_PROFILE_DEST='/etc/apparmor.d/${executable}'

# Remove and unload apparmor profile.
if [ -f "$APPARMOR_PROFILE_DEST" ]; then
  # Unload the profile from the running kernel before deleting the file so the
  # policy is not left enforced until the next reboot. Mirror the chroot guard
  # used in the after-install script: live AppArmor operations are not
  # meaningful inside a chroot.
  # https://wiki.debian.org/AppArmor/HowToUse
  if apparmor_status --enabled > /dev/null 2>&1; then
    if ! { [ -x '/usr/bin/ischroot' ] && /usr/bin/ischroot; } && hash apparmor_parser 2>/dev/null; then
      apparmor_parser --remove "$APPARMOR_PROFILE_DEST" || true
    fi
  fi
  rm -f "$APPARMOR_PROFILE_DEST"
fi
