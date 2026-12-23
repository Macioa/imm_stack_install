# syntax=docker/dockerfile:1
# Shared mobile stages (reactnativecommunity/react-native-android:v22.0: Ubuntu, JDK, Android SDK, Node).
# Mobile components build FROM mobile_deps; a release dockerfile inlines them.
# Android only: iOS builds need macOS and Xcode.
#   mobile_toolchain: the Android image with pnpm
#   mobile_deps:      the apps/ workspace's packages, cached until a manifest changes

FROM reactnativecommunity/react-native-android:v22.0 AS mobile_toolchain
RUN npm install -g pnpm
WORKDIR /app

FROM mobile_toolchain AS mobile_deps
COPY apps/package.json apps/pnpm-lock.yaml apps/pnpm-workspace.yaml apps/
# The workspace's storeDir is the host's: the build keeps its own store in a cache mount
RUN --mount=type=cache,target=/pnpm/store cd apps && \
    pnpm install --frozen-lockfile --store-dir /pnpm/store --config.package-import-method=copy
