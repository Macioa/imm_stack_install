# syntax=docker/dockerfile:1
# order_worker: my_app_order_worker on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS order_worker_release
RUN mix release.component order_worker /release

FROM elixir_runtime AS order_worker
COPY --chown=app:app --from=order_worker_release /release ./
CMD ["bin/order_worker", "start"]
