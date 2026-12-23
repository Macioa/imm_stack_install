# syntax=docker/dockerfile:1
# Shared Node runtime (Alpine) for UI components; their release is built in elixir_build
FROM node:22-alpine AS node_runtime
WORKDIR /app
RUN chown node:node /app
USER node
ENV NODE_ENV=production PORT=4000
EXPOSE 4000
