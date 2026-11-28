# Oracle image: EmmyLua analyzer CLI tools at the version Tarantool pins.
FROM rust:1-bookworm AS build
ARG EMMYLUA_VERSION=0.25.1
RUN cargo install --locked emmylua_check --version ${EMMYLUA_VERSION} \
 && cargo install --locked emmylua_doc_cli --version ${EMMYLUA_VERSION} \
 && rm -rf /usr/local/cargo/registry

FROM debian:bookworm-slim
COPY --from=build /usr/local/cargo/bin/emmylua_check /usr/local/cargo/bin/emmylua_doc_cli /usr/local/bin/
RUN apt-get update && apt-get install -y --no-install-recommends jq ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /src
