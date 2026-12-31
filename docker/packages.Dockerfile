# syntax=docker/dockerfile:1
# Folders of the plugins that have a program, a library or a database. The others are
# packed as they are. plugins.yaml names the stage of each one:
#
#   docker build --file docker/packages.Dockerfile --target package-waf --output FOLDER .

# cargo-auditable writes the list of the crates in the programs, for the scanners. Not Rust
# 1.99 or later: its LLVM 23 compiles is_ascii_alphanumeric() to slower code, and the engine
# of the plugin waf inspects 4% fewer requests. Measure again before an update, and remove
# the limit from .github/dependabot.yml.
FROM rust:1.98.1-alpine@sha256:7cc1c22d77d9432f7fe012a70e6d3e555af54c2a6832700ed7d553f1769ae89f AS rust
RUN apk add --no-cache build-base \
 && cargo install --locked --version 0.7.8 cargo-auditable
WORKDIR /src

# Engine of the plugin waf.
FROM rust AS waf
COPY plugins/waf/source/Cargo.toml plugins/waf/source/Cargo.lock plugins/waf/source/rules.conf ./
COPY plugins/waf/source/src src
RUN cargo auditable build --release --locked
COPY licenses licenses
RUN licenses/collect.sh rust . > /licenses.txt

# The rules of OWASP, from their Go module.
FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS rules
COPY plugins/waf/source waf
RUN waf/rules.sh /rules
# For the SBOM: the build reads the files in CycloneDX that it finds in a package.
RUN cd waf/reference \
 && go list -m -f '{"bomFormat": "CycloneDX", "specVersion": "1.6", "components": [{"type": "library", "name": "OWASP Core Rule Set", "version": "{{.Version}}", "purl": "pkg:golang/{{.Path}}@{{.Version}}"}]}' \
      github.com/corazawaf/coraza-coreruleset/v4 > /rules/rules.cdx.json

FROM scratch AS package-waf
COPY --exclude=source plugins/waf /
COPY --from=waf /src/target/release/soaig-waf /bin/
COPY --from=waf /licenses.txt /
COPY --from=rules /rules /rules

# Engine of the plugin data-mapper.
FROM rust AS mapper
COPY plugins/data-mapper/source/Cargo.toml plugins/data-mapper/source/Cargo.lock ./
COPY plugins/data-mapper/source/src src
RUN cargo auditable build --release --locked
COPY licenses licenses
RUN licenses/collect.sh rust . > /licenses.txt

FROM scratch AS package-data-mapper
COPY --exclude=source plugins/data-mapper /
COPY --from=mapper /src/target/release/soaig-mapper /bin/
COPY --from=mapper /licenses.txt /

# Countries of the addresses, for the plugin geoip. In the public domain (PDDL). It changes
# every day under the same name: this is the only download without a fixed version.
FROM scratch AS countries
ADD --chmod=644 https://github.com/sapics/ip-location-db/releases/download/latest/user-country.mmdb /country.mmdb

# Its version is the day when it was published.
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS countries-sbom
COPY --from=countries /country.mmdb /
RUN date -u -r /country.mmdb '+{"bomFormat": "CycloneDX", "specVersion": "1.6", "components": [{"type": "library", "name": "ip-location-db", "version": "%F", "purl": "pkg:github/sapics/ip-location-db@%F"}]}' \
      > /country.cdx.json

FROM scratch AS package-geoip
COPY plugins/geoip /
COPY --from=countries /country.mmdb /
COPY --from=countries-sbom /country.cdx.json /

# Library of gzip of the plugin compression, faster than the one of the image. Rust only
# makes a library for musl when it links the C library dynamically.
FROM rust AS gzip
COPY plugins/compression/source/Cargo.toml plugins/compression/source/Cargo.lock ./
COPY plugins/compression/source/src src
RUN RUSTFLAGS="-C target-feature=-crt-static" cargo auditable build --release --locked
COPY licenses licenses
RUN licenses/collect.sh rust . > /licenses.txt

# The image of the gateway does not have the other libraries. Brotli has two of them: the
# first one looks for the other in its own folder.
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS encoders
RUN apk add --no-cache brotli-libs patchelf zstd-libs \
 && mkdir /lib-compression \
 && cp -L /usr/lib/libbrotlicommon.so.1 /usr/lib/libbrotlienc.so.1 /usr/lib/libzstd.so.1 /lib-compression/ \
 && patchelf --set-rpath '$ORIGIN' /lib-compression/libbrotlienc.so.1
# Without the database of Alpine, the SBOM of the package needs their versions.
RUN apk info --installed --verbose brotli-libs zstd-libs | sed 's/-\([0-9][^-]*-r[0-9]*\)$/ \1/' | awk ' \
  { parts = parts (NR > 1 ? ", " : "") "{\"type\": \"library\", \"name\": \"" $1 "\", \"version\": \"" $2 "\", \"purl\": \"pkg:apk/alpine/" $1 "@" $2 "\"}" } \
  END { print "{\"bomFormat\": \"CycloneDX\", \"specVersion\": \"1.6\", \"components\": [" parts "]}" }' > /lib-compression/alpine.cdx.json
COPY licenses licenses
COPY --from=gzip /licenses.txt /gzip.txt
RUN { licenses/collect.sh texts brotli zstd; cat /gzip.txt; } > /licenses.txt

FROM scratch AS package-compression
COPY --exclude=source plugins/compression /
COPY --from=encoders /lib-compression /lib
COPY --from=gzip /src/target/release/libz.so /lib/libz.so.1
COPY --from=encoders /licenses.txt /
