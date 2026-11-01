# Versions are pinned: a JA4 value is only comparable across runs if the code
# that computed it did not change in between.
FROM zeek/zeek:9.0.0

# The JA4+ plugin is C++ and gets compiled during `zkg install`, but the runtime
# image ships neither a toolchain nor the OpenSSL headers. Build deps go in and
# come straight back out. tcpdump stays: the sensor records pcaps, Zeek reads
# them afterwards.
RUN apt-get update -qq \
 && apt-get install -y -qq --no-install-recommends cmake g++ make libssl-dev tcpdump \
 && zkg autoconfig --force \
 && zkg install --force --version v1.0.1 https://github.com/FoxIO-LLC/ja4 \
 && apt-get purge -y -qq cmake g++ make libssl-dev \
 && apt-get autoremove -y -qq \
 && rm -rf /var/lib/apt/lists/*
