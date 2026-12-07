#!/bin/sh
set -eu
name=${PROCTOR_INSTANCE_NAME:?}
dir=${PROCTOR_INSTANCE_DIR:?}
index=${PROCTOR_INSTANCE:?}
base=$((18340 + 10 * (index - 1)))
github_port=$((base + 1))
streaming_port=$((base + 2))
container="$name-desk"
docker_bin=$(command -v docker)
docker_socket=/var/run/docker.sock
arch=$(docker version --format '{{.Server.Arch}}')
program_dir=$dir/program
rm -rf "$program_dir"
if [ -n "${T2_PROCTOR_PROGRAM:-}" ]; then
	: "${T2_PROCTOR_PROGRAM_SHA256:?T2_PROCTOR_PROGRAM needs the SHA-256 its build gave}"
	case $T2_PROCTOR_PROGRAM in
	/*) program=$T2_PROCTOR_PROGRAM ;;
	*)
		echo "T2_PROCTOR_PROGRAM must be an absolute path, so every instance mounts and names the same file: $T2_PROCTOR_PROGRAM" >&2
		exit 1
		;;
	esac
	[ -f "$program" ] && [ ! -L "$program" ] || {
		echo "T2_PROCTOR_PROGRAM isn't a regular file: $program" >&2
		exit 1
	}
else
	mkdir -m 700 "$program_dir"
	program=$program_dir/t2
	GOTOOLCHAIN=go1.27.4 GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -trimpath -o "$program" ./cmd/t2
	chmod 755 "$program"
fi
rm -rf "${dir:?}/certs"
mkdir -p "$dir/certs"
certs="$dir/certs"
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$certs/ca.key" -out "$certs/ca.pem" -days 2 -subj "/CN=$name-sim-ca" \
	-addext basicConstraints=critical,CA:TRUE -addext keyUsage=critical,keyCertSign 2>/dev/null
openssl req -newkey rsa:2048 -nodes -keyout "$certs/sim.key" -out "$certs/sim.csr" -subj "/CN=$name-sim" 2>/dev/null
printf 'subjectAltName=DNS:api.github.com,DNS:streaming.assemblyai.com,IP:127.0.0.1\nextendedKeyUsage=serverAuth\n' >"$certs/ext"
openssl x509 -req -in "$certs/sim.csr" -CA "$certs/ca.pem" -CAkey "$certs/ca.key" -CAcreateserial -out "$certs/sim.pem" -days 2 -extfile "$certs/ext" 2>/dev/null
rm -f "$certs/ca.key" "$certs/sim.csr"
start_sim() {
	sim=$1
	routes=$2
	port=$3
	proctor-sim "$sim" --file "$routes" --addr "${T2_PROCTOR_SIM_BIND:-127.0.0.1}:$port" --cert "$certs/sim.pem" --key "$certs/sim.key" >"$dir/sim-$sim.log" 2>&1 &
	echo $! >"$dir/sim-$sim.pid"
	i=0
	until curl -fsS --cacert "$certs/ca.pem" "https://127.0.0.1:$port/__proctor/routes" >/dev/null 2>&1; do
		i=$((i + 1))
		if ! kill -0 "$(cat "$dir/sim-$sim.pid")" 2>/dev/null || [ "$i" -ge 50 ]; then
			cat "$dir/sim-$sim.log" >&2
			exit 1
		fi
		sleep 0.1
	done
}
start_sim http proctor/environments/sims/github.yaml "$github_port"
start_sim ws proctor/environments/sims/stream.yaml "$streaming_port"
docker rm -f "$container" >/dev/null 2>&1 || true
docker run -d --name "$container" --label proctor-adopt=t2 --label "proctor-instance=$name" \
	--memory 768m --cpus 2 --sysctl net.ipv4.ip_unprivileged_port_start=0 --tmpfs /dev/input:mode=1777 \
	--add-host host.docker.internal:host-gateway --add-host api.github.com:127.0.0.2 --add-host streaming.assemblyai.com:127.0.0.3 \
	-e "DESK_GITHUB_PORT=$github_port" -e "DESK_STREAMING_PORT=$streaming_port" \
	-v "$certs/ca.pem:/certs/ca.pem:ro" -v "$program:/opt/t2/t2:ro" \
	proctor-adopt-t2-desk:dev >/dev/null
i=0
until docker exec "$container" test -f /tmp/desk/ready 2>/dev/null; do
	i=$((i + 1))
	if [ "$i" -ge 100 ]; then
		docker logs "$container" >&2
		exit 1
	fi
	sleep 0.2
done
cat >"$dir/binding.yaml.part" <<YAML
environment: $name
drivers:
  desk:
    container: { name: $container, socket: $docker_socket }
  desktop:
    wrapper: [$docker_bin, exec, -i, $container]
    audio_sink: mic
  files:
    container: { name: $container, socket: $docker_socket }
    roots: { home: /home/desk }
  stream:
    endpoint: https://127.0.0.1:$streaming_port
    ca_bundle: $certs/ca.pem
  github:
    endpoint: https://127.0.0.1:$github_port
    ca_bundle: $certs/ca.pem
YAML
if [ -n "${T2_PROCTOR_PROGRAM:-}" ]; then
	printf 'programs:\n  t2: { path: "%s", built_sha256: "%s" }\n' "$program" "$T2_PROCTOR_PROGRAM_SHA256" >>"$dir/binding.yaml.part"
fi
mv -f "$dir/binding.yaml.part" "$dir/binding.yaml"
echo "up: $container, github sim on $github_port, streaming sim on $streaming_port"
