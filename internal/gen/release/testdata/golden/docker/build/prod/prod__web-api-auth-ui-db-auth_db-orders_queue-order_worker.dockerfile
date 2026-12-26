# syntax=docker/dockerfile:1
# Release prod__web-api-auth-ui-db-auth_db-orders_queue-order_worker for prod: written once, never overwritten.
# Targets: web, api, auth, ui, db, auth_db, orders_queue, order_worker
#   docker build -f docker/build/prod/prod__web-api-auth-ui-db-auth_db-orders_queue-order_worker.dockerfile --target <component> .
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

# Shared Node runtime (Alpine) for UI components; their release is built in elixir_build
FROM node:22-alpine AS node_runtime
WORKDIR /app
RUN chown node:node /app
USER node
ENV NODE_ENV=production PORT=4000
EXPOSE 4000

# Shared Postgres stages (Alpine). Each database component builds FROM one of them, so every
# database with the same aspects shares one image.
#   pg, pg_time_series (TimescaleDB), pg_vector (pgvector), pg_time_series_vector

FROM postgres:17-alpine AS pg_base
# POSTGRES_DATABASES=a,b creates several databases on one server (the single server compose)
COPY --chmod=755 <<'EOF' /docker-entrypoint-initdb.d/00_databases.sh
#!/bin/sh
set -e
for db in $(echo "${POSTGRES_DATABASES:-}" | tr ',' ' '); do
  psql -U "$POSTGRES_USER" -tc "SELECT 1 FROM pg_database WHERE datname = '$db'" | grep -q 1 || \
    psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -c "CREATE DATABASE \"$db\""
done
EOF
HEALTHCHECK --interval=2s --timeout=3s --retries=30 CMD pg_isready -h 127.0.0.1 -U "$POSTGRES_USER"

FROM pg_base AS pg

FROM postgres:17-alpine AS pg_vector_build
RUN apk add --no-cache build-base git && \
    git clone --depth 1 --branch v0.8.0 https://github.com/pgvector/pgvector.git /pgvector && \
    cd /pgvector && make with_llvm=no && make install with_llvm=no DESTDIR=/out

FROM pg_base AS pg_vector
COPY --from=pg_vector_build /out/usr/local /usr/local

FROM timescale/timescaledb:latest-pg17 AS pg_time_series
COPY --from=pg_base /docker-entrypoint-initdb.d/00_databases.sh /docker-entrypoint-initdb.d/
HEALTHCHECK --interval=2s --timeout=3s --retries=30 CMD pg_isready -h 127.0.0.1 -U "$POSTGRES_USER"

FROM pg_time_series AS pg_time_series_vector
COPY --from=pg_vector_build /out/usr/local /usr/local

# web: my_app_web on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS web_release
RUN mix release.component web /release

FROM elixir_runtime AS web
ENV APP_ENV=prod
COPY --chown=app:app --from=web_release /release ./
EXPOSE 4000
CMD ["bin/web", "start"]

# api: my_app_api on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS api_release
RUN mix release.component api /release

FROM elixir_runtime AS api
ENV APP_ENV=prod
COPY --chown=app:app --from=api_release /release ./
EXPOSE 4001
CMD ["bin/api", "start"]

# auth: my_app_auth on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS auth_release
RUN mix release.component auth /release

FROM elixir_runtime AS auth
ENV APP_ENV=prod
COPY --chown=app:app --from=auth_release /release ./
EXPOSE 4002
CMD ["bin/auth", "start"]

# ui: my_app_ui on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, node_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS ui_release
RUN mix release.component ui /release

FROM node_runtime AS ui
COPY --chown=node:node --from=ui_release /release ./
CMD ["sh", "bin/ui"]

# db: my_app_db on its own, for every env. Builds FROM the shared stages in docker/shared
# (pg); compose supplies them as build contexts, a release dockerfile inlines them.

FROM pg AS db
ENV POSTGRES_DB=my_app_db

# auth_db: my_app_auth_db on its own, for every env. Builds FROM the shared stages in docker/shared
# (pg_time_series_vector); compose supplies them as build contexts, a release dockerfile inlines them.

FROM pg_time_series_vector AS auth_db
ENV POSTGRES_DB=my_app_auth_db

# orders_queue: my_app_orders_queue on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS orders_queue_release
RUN mix release.component orders_queue /release

FROM elixir_runtime AS orders_queue
ENV APP_ENV=prod
COPY --chown=app:app --from=orders_queue_release /release ./
CMD ["bin/orders_queue", "start"]

# order_worker: my_app_order_worker on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS order_worker_release
RUN mix release.component order_worker /release

FROM elixir_runtime AS order_worker
ENV APP_ENV=prod
COPY --chown=app:app --from=order_worker_release /release ./
CMD ["bin/order_worker", "start"]
