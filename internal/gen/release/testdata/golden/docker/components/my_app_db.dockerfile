# syntax=docker/dockerfile:1
# db: my_app_db on its own, for every env. Builds FROM the shared stages in docker/shared
# (pg); compose supplies them as build contexts, a release dockerfile inlines them.

FROM pg AS db
ENV POSTGRES_DB=my_app_db
