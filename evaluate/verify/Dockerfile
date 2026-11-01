# FoxIO's Python reference for JA4, on top of tshark's TLS dissector. It shares
# no code with the Zeek plugin, which is the point: agreement between the two is
# evidence that the sensor's fingerprints are right, not just consistent.
FROM debian:trixie-slim

ARG JA4_COMMIT=c6469a7b0dbf8fe963810162429fbfd9d1acc4d5

RUN apt-get update -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends tshark python3 curl ca-certificates \
 && mkdir /ja4 \
 && for f in ja4.py common.py ja4h.py ja4ssh.py ja4x.py; do \
      curl -fsSL -o /ja4/$f https://raw.githubusercontent.com/FoxIO-LLC/ja4/$JA4_COMMIT/python/$f; done \
 && apt-get purge -y -qq curl && apt-get autoremove -y -qq \
 && rm -rf /var/lib/apt/lists/*

ENTRYPOINT ["python3", "/ja4/ja4.py"]
