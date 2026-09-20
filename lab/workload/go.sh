# dockerd is the Go TLS client here: registry pulls speak TLS from Go's crypto/tls.
docker pull -q alpine:latest >/dev/null 2>&1 || true
docker pull -q busybox:latest >/dev/null 2>&1 || true
