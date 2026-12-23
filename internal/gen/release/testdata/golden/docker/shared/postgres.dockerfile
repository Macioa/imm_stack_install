# syntax=docker/dockerfile:1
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
