# FoxIO's Python reference for JA4, on top of tshark's TLS dissector.
#
# Why:
#   - It shares no code with the Zeek plugin: agreement between the two is
#     evidence that the sensor's fingerprints are right, not just consistent.
#   - The base and tshark are pinned: a rebuild must reproduce the dissector
#     the verify results were computed with, or fail.
FROM debian:13.7-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2

ARG JA4_COMMIT=c6469a7b0dbf8fe963810162429fbfd9d1acc4d5

RUN apt-get update -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends tshark=4.4.19-0+deb13u1 python3 curl ca-certificates \
 && mkdir /ja4 \
 && for f in ja4.py common.py ja4h.py ja4ssh.py ja4x.py; do \
      curl -fsSL -o /ja4/$f https://raw.githubusercontent.com/FoxIO-LLC/ja4/$JA4_COMMIT/python/$f; done \
 && apt-get purge -y -qq curl && apt-get autoremove -y -qq \
 && rm -rf /var/lib/apt/lists/*

ENTRYPOINT ["python3", "/ja4/ja4.py"]
