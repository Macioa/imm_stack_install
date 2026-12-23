# syntax=docker/dockerfile:1
# web: my_app_web on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS web_release
RUN mix release.component web /release

FROM elixir_runtime AS web
COPY --chown=app:app --from=web_release /release ./
EXPOSE 4000
CMD ["bin/web", "start"]
