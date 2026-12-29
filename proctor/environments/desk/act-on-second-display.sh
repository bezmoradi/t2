#!/bin/sh
while /usr/bin/pgrep -f "^/usr/bin/xdotool keyup" >/dev/null; do
	/usr/bin/sleep 0.05
done
exec /usr/bin/pkill "-$1" -f "^/usr/bin/Xvfb :97 "
