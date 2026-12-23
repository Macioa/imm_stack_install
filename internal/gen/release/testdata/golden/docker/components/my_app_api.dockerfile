# syntax=docker/dockerfile:1
# api: my_app_api on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS api_release
RUN mix release.component api /release

FROM elixir_runtime AS api
COPY --chown=app:app --from=api_release /release ./
EXPOSE 4001
CMD ["bin/api", "start"]
