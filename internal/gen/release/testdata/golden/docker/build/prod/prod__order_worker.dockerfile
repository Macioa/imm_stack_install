# syntax=docker/dockerfile:1
# Release prod__order_worker for prod: written once, never overwritten.
# Targets: order_worker
#   docker build -f docker/build/prod/prod__order_worker.dockerfile --target <component> .
# The images hold no secret: run them with INFISICAL_PROJECT_ID, INFISICAL_ENV,
# INFISICAL_CLIENT_ID and INFISICAL_CLIENT_SECRET, and every setting is read from Infisical as they start.

# Shared Elixir stages (Alpine). Components build FROM elixir_build and elixir_runtime;
# compose builds each stage once, and a release dockerfile inlines them.
#   elixir_toolchain: OS packages, Hex and Rebar (also the dev container that mounts the source)
#   elixir_deps:      dependencies, cached until a manifest or config changes
#   elixir_build:     the whole umbrella compiled, ready for any component's release
#   elixir_server:    the whole umbrella as one server (the single server compose)
#   elixir_runtime:   what a release needs to run
# No stage holds a secret or an env's settings: <App>.Settings loads them each time a container
# starts. Crash dumps are off, since one would write them to disk.

FROM elixir:1.20-alpine AS elixir_toolchain
RUN apk add --no-cache build-base cmake git nodejs npm bash postgresql-dev inotify-tools && npm install -g pnpm && \
    mix local.hex --force && mix local.rebar --force
WORKDIR /app

# Only dependency manifests, so a source edit does not invalidate the deps layer
FROM alpine:3.22 AS elixir_manifests
COPY apps /apps
RUN find /apps -type f ! -name mix.exs ! -name package.json ! -name pnpm-lock.yaml ! -name pnpm-workspace.yaml -delete

FROM elixir_toolchain AS elixir_deps
ARG MIX_ENV=prod
ENV MIX_ENV=$MIX_ENV
COPY mix.exs mix.lock ./
COPY config config
COPY --from=elixir_manifests /apps apps
RUN mix deps.get && mix deps.compile --skip-umbrella-children

FROM elixir_deps AS elixir_build
COPY apps apps
RUN mix compile && mix phx.digest

FROM elixir_build AS elixir_server
# Every app runs here, so every spec is written (when auto_swagger is on)
RUN mix swagger.update --auto
ENV PHX_SERVER=true ERL_CRASH_DUMP_BYTES=0
CMD ["sh", "-c", "mix ecto.migrate --no-compile && mix phx.server --no-compile --no-deps-check"]

FROM alpine:3.22 AS elixir_runtime
RUN apk add --no-cache libstdc++ openssl ncurses-libs ca-certificates && \
    addgroup -S app && adduser -S -G app -h /app app
# AWS signs its databases' certificates itself: DATABASE_SSL_CA names this file there
RUN wget -qO /tmp/rds.pem https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem && \
    cat /etc/ssl/certs/ca-certificates.crt /tmp/rds.pem > /etc/ssl/aws-databases.pem && rm /tmp/rds.pem
WORKDIR /app
USER app
ENV PHX_SERVER=true ERL_CRASH_DUMP_BYTES=0

# order_worker: my_app_order_worker on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS order_worker_release
RUN mix release.component order_worker /release

FROM elixir_runtime AS order_worker
ENV APP_ENV=prod
COPY --chown=app:app --from=order_worker_release /release ./
CMD ["bin/order_worker", "start"]
