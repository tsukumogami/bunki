#!/bin/sh
# The deb's prerm. It drops the bunki alternative (/usr/bin/bunki ->
# /etc/alternatives/bunki -> /opt/bunki/bunki) while /opt/bunki/bunki still
# exists. electron-builder's own after-remove script does this in postrm,
# after dpkg has deleted the files, so update-alternatives warned on every
# remove that the alternative didn't exist and its link was dangling. On an
# upgrade the alternative stays: the new package's postinst registers it
# again either way.
set -e

case "$1" in
  remove | deconfigure)
    if type update-alternatives > /dev/null 2>&1; then
      update-alternatives --remove bunki /opt/bunki/bunki
    fi
    ;;
esac

exit 0
