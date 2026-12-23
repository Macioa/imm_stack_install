# syntax=docker/dockerfile:1
# auth: my_app_auth on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS auth_release
RUN mix release.component auth /release

FROM elixir_runtime AS auth
COPY --chown=app:app --from=auth_release /release ./
EXPOSE 4002
CMD ["bin/auth", "start"]
