FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends tini xvfb xdotool xclip pulseaudio pulseaudio-utils dbus at-spi2-core socat procps \
      python3 python3-xlib python3-gi gir1.2-gtk-3.0 gir1.2-atspi-2.0 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd -m -d /home/desk -s /bin/sh desk \
 && mkdir -p -m 1777 /tmp/.X11-unix
RUN for tool in xdotool parecord; do \
      dir=/opt/path-without-$tool; mkdir -p "$dir"; \
      for f in /usr/bin/*; do ln -s "$f" "$dir/"; done; \
      rm "$dir/$tool"; \
    done
ENV DISPLAY=:99 HOME=/home/desk XDG_RUNTIME_DIR=/tmp/desk/runtime DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/desk/bus \
    SSL_CERT_FILE=/certs/ca.pem LANG=
COPY desk/ /desk/
USER desk
ENTRYPOINT ["/usr/bin/tini", "--", "sh", "/desk/init.sh"]
