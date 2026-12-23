#!/bin/sh
set -u
name=${PROCTOR_INSTANCE_NAME:?}
dir=${PROCTOR_INSTANCE_DIR:?}
docker rm -f "$name-desk" >/dev/null 2>&1
if [ -f "$dir/sim-http.pid" ]; then
	kill "$(cat "$dir/sim-http.pid")" 2>/dev/null
	rm -f "$dir/sim-http.pid"
fi
exit 0
