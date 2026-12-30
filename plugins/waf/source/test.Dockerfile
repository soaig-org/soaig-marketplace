# syntax=docker/dockerfile:1
# Tests of the engine of the plugin waf. Never published.
FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS reference
WORKDIR /src
COPY plugins/waf/source/reference/go.mod plugins/waf/source/reference/go.sum reference/
RUN go -C reference mod download
COPY plugins/waf/source ./
RUN ./rules.sh /out/crs && go -C reference run . > /out/reference.jsonl

# The same version as in docker/packages.Dockerfile.
FROM rust:1.98.1-alpine@sha256:7cc1c22d77d9432f7fe012a70e6d3e555af54c2a6832700ed7d553f1769ae89f
RUN apk add --no-cache build-base \
 && rustup component add clippy llvm-tools rustfmt \
 && cargo install --locked --version 0.9.4 cargo-llvm-cov
WORKDIR /src/source
# A test reads the schema of the plugin.
COPY plugins/waf/schema.json /src/
COPY plugins/waf/source ./
COPY --from=reference /out/ ./
ENTRYPOINT ["sh", "test.sh"]
