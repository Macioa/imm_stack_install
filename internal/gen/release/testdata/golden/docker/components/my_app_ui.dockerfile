# syntax=docker/dockerfile:1
# ui: my_app_ui on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, node_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS ui_release
RUN mix release.component ui /release

FROM node_runtime AS ui
COPY --chown=node:node --from=ui_release /release ./
CMD ["sh", "bin/ui"]
