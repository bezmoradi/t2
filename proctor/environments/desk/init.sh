#!/bin/sh
set -eu
state=/tmp/desk
mkdir -p "$state" "$XDG_RUNTIME_DIR"
chmod 700 "$XDG_RUNTIME_DIR"
wait_for() {
	i=0
	until "$@" >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt 100 ] || exit 1
		sleep 0.1
	done
}
Xvfb :99 -screen 0 800x600x24 -nolisten tcp -noreset >"$state/xvfb.log" 2>&1 &
dbus-daemon --session --address="$DBUS_SESSION_BUS_ADDRESS" --nofork --nopidfile >"$state/dbus.log" 2>&1 &
pulseaudio --daemonize=yes --exit-idle-time=-1 --disallow-exit --log-target="file:$state/pulse.log"
wait_for pactl info
pactl unload-module module-suspend-on-idle
pactl load-module module-null-sink sink_name=mic >/dev/null
pactl load-module module-remap-source master=mic.monitor source_name=desk_mic >/dev/null
pactl set-default-source desk_mic
pacat --latency-msec=20 -d mic </dev/zero &
microphone_streams_at_full_rate() {
	[ "$(timeout 0.6 parecord --raw --format=s16le --rate=16000 --channels=1 --latency-msec=20 | wc -c)" -ge 16000 ]
}
wait_for microphone_streams_at_full_rate
socat TCP-LISTEN:443,bind=127.0.0.2,fork,reuseaddr "TCP:host.docker.internal:${DESK_GITHUB_PORT}" &
socat TCP-LISTEN:443,bind=127.0.0.3,fork,reuseaddr "TCP:host.docker.internal:${DESK_STREAMING_PORT}" &
wait_for xdotool getmouselocation
wait_for dbus-send --session --dest=org.freedesktop.DBus --type=method_call --print-reply / org.freedesktop.DBus.ListNames
dbus-send --session --dest=org.a11y.Bus --type=method_call --print-reply /org/a11y/bus org.a11y.Bus.GetAddress >/dev/null 2>&1 || true
touch "$state/ready"
exec sleep infinity
