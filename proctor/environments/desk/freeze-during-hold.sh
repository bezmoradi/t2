#!/bin/sh
set -eu
/usr/bin/xdotool keydown ctrl+shift
until /usr/bin/pgrep -x parecord >/dev/null; do
	/usr/bin/sleep 0.02
done
exec /usr/bin/pkill -STOP -f "^/usr/bin/Xvfb :97 "
