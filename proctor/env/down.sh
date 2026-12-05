#!/bin/sh
set -u
name=${PROCTOR_INSTANCE_NAME:?}
dir=${PROCTOR_INSTANCE_DIR:?}
docker rm -f "$name-desk" >/dev/null 2>&1
for sim in http ws; do
	if [ -f "$dir/sim-$sim.pid" ]; then
		kill "$(cat "$dir/sim-$sim.pid")" 2>/dev/null
		rm -f "$dir/sim-$sim.pid"
	fi
done
exit 0
