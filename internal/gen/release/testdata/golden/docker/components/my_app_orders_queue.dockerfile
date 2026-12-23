# syntax=docker/dockerfile:1
# orders_queue: my_app_orders_queue on its own, for every env. Builds FROM the shared stages in docker/shared
# (elixir_build, elixir_runtime); compose supplies them as build contexts, a release dockerfile inlines them.

FROM elixir_build AS orders_queue_release
RUN mix release.component orders_queue /release

FROM elixir_runtime AS orders_queue
COPY --chown=app:app --from=orders_queue_release /release ./
CMD ["bin/orders_queue", "start"]
