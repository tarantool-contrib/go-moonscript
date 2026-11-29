# The image of scripts/check-emmylua-runtime.sh: the LuaJIT of the CI's
# Ubuntu, which runs the corpus's code for internal/emmyoracle.
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends luajit && rm -rf /var/lib/apt/lists/*
