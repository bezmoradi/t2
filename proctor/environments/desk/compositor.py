#!/usr/bin/python3
import os
import pathlib
import socket

path = pathlib.Path(os.environ["XDG_RUNTIME_DIR"], "wayland-9")
path.unlink(missing_ok=True)
listener = socket.socket(socket.AF_UNIX)
listener.bind(str(path))
listener.listen()
clients = []
while True:
    clients.append(listener.accept())
    print(f"clients: {len(clients)}", flush=True)
