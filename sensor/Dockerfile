FROM zeek/zeek:latest

# The JA4+ plugin is C++ and gets compiled during `zkg install`, but the runtime
# image ships neither a toolchain nor the OpenSSL headers. Build deps go in and
# come straight back out.
RUN apt-get update -qq \
 && apt-get install -y -qq --no-install-recommends cmake g++ make libssl-dev \
 && zkg autoconfig --force \
 && zkg install --force https://github.com/FoxIO-LLC/ja4 \
 && apt-get purge -y -qq cmake g++ make libssl-dev \
 && apt-get autoremove -y -qq \
 && rm -rf /var/lib/apt/lists/*
