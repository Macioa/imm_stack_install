# syntax=docker/dockerfile:1
# auth_db: my_app_auth_db on its own, for every env. Builds FROM the shared stages in docker/shared
# (pg_time_series_vector); compose supplies them as build contexts, a release dockerfile inlines them.

FROM pg_time_series_vector AS auth_db
ENV POSTGRES_DB=my_app_auth_db
