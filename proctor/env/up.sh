#!/bin/sh
set -eu
name=${PROCTOR_INSTANCE_NAME:?}
dir=${PROCTOR_INSTANCE_DIR:?}
index=${PROCTOR_INSTANCE:?}
base=$((18340 + 10 * (index - 1)))
github_port=$((base + 1))
container="$name-desk"
docker_bin=$(command -v docker)
docker_socket=/var/run/docker.sock
sim_bind=${T2_PROCTOR_SIM_BIND:-127.0.0.1}
sim_host=$sim_bind
[ "$sim_bind" != 0.0.0.0 ] || sim_host=127.0.0.1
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
	scripts/build-for-proctor.sh "$program" "$arch"
fi
rm -rf "${dir:?}/certs"
mkdir -p "$dir/certs"
certs="$dir/certs"
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$certs/ca.key" -out "$certs/ca.pem" -days 2 -subj "/CN=$name-sim-ca" \
	-addext basicConstraints=critical,CA:TRUE -addext keyUsage=critical,keyCertSign 2>/dev/null
openssl req -newkey rsa:2048 -nodes -keyout "$certs/sim.key" -out "$certs/sim.csr" -subj "/CN=$name-sim" 2>/dev/null
printf 'subjectAltName=DNS:api.github.com,DNS:github.com,DNS:huggingface.co,IP:%s\nextendedKeyUsage=serverAuth\n' "$sim_host" >"$certs/ext"
openssl x509 -req -in "$certs/sim.csr" -CA "$certs/ca.pem" -CAkey "$certs/ca.key" -CAcreateserial -out "$certs/sim.pem" -days 2 -extfile "$certs/ext" 2>/dev/null
rm -f "$certs/ca.key" "$certs/sim.csr"
proctor-sim http --file proctor/environments/sims/github.yaml --addr "$sim_bind:$github_port" --cert "$certs/sim.pem" --key "$certs/sim.key" >"$dir/sim-http.log" 2>&1 &
echo $! >"$dir/sim-http.pid"
i=0
until curl -fsS --cacert "$certs/ca.pem" "https://$sim_host:$github_port/__proctor/routes" >/dev/null 2>&1; do
	i=$((i + 1))
	if ! kill -0 "$(cat "$dir/sim-http.pid")" 2>/dev/null || [ "$i" -ge 50 ]; then
		cat "$dir/sim-http.log" >&2
		exit 1
	fi
	sleep 0.1
done
set --
if [ -n "${MEASURE_DIR:-}" ]; then
	set -- --mount "type=bind,src=$MEASURE_DIR,dst=$MEASURE_DIR"
fi
docker rm -f "$container" >/dev/null 2>&1 || true
docker run -d "$@" --name "$container" --label proctor-adopt=t2 --label "proctor-instance=$name" \
	--memory 768m --cpus 2 --sysctl net.ipv4.ip_unprivileged_port_start=0 --tmpfs /dev/input:mode=1777 \
	--add-host host.docker.internal:host-gateway --add-host api.github.com:127.0.0.2 --add-host github.com:127.0.0.2 --add-host huggingface.co:127.0.0.2 \
	-e "DESK_GITHUB_PORT=$github_port" \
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
  github:
    endpoint: https://$sim_host:$github_port
    ca_bundle: $certs/ca.pem
YAML
if [ -n "${T2_PROCTOR_PROGRAM:-}" ]; then
	printf 'programs:\n  t2: { path: "%s", built_sha256: "%s" }\n' "$program" "$T2_PROCTOR_PROGRAM_SHA256" >>"$dir/binding.yaml.part"
fi
mv -f "$dir/binding.yaml.part" "$dir/binding.yaml"
echo "up: $container, github sim on $github_port"
