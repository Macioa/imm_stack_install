# syntax=docker/dockerfile:1
# Release prod__mobile for prod: written once, never overwritten.
# Targets: mobile
#   docker build -f docker/build/prod/prod__mobile.dockerfile --target <component> .
# The images hold no secret: run them with INFISICAL_PROJECT_ID, INFISICAL_ENV,
# INFISICAL_CLIENT_ID and INFISICAL_CLIENT_SECRET, and every setting is read from Infisical as they start.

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

# mobile: my_app_mobile, compiled for Android. Builds FROM the shared stages in docker/shared
# (mobile_deps); a release dockerfile inlines them. Not a service: the last stage holds only the
# .apk and .aab, so build it with --output, never in compose.
#   infisical run --env=prod -- docker build -f docker/build/prod/prod__mobile.dockerfile --target mobile \
#     --secret id=keystore,env=MOBILE_ANDROID_KEYSTORE_BASE64 \
#     --secret id=keystore_password,env=MOBILE_ANDROID_KEYSTORE_PASSWORD \
#     --secret id=key_alias,env=MOBILE_ANDROID_KEY_ALIAS \
#     --secret id=key_password,env=MOBILE_ANDROID_KEY_PASSWORD \
#     --output type=local,dest=docker/build/prod/mobile .
# Without the secrets the build is signed with the debug key: fine for testing, not for the stores.

FROM mobile_deps AS mobile_source
# The whole workspace: the app and the shared lib/typescript code it imports
COPY apps apps
WORKDIR /app/apps/my_app_mobile
RUN npx expo prebuild --platform android --no-install --clean

FROM mobile_source AS mobile_android
RUN --mount=type=cache,target=/root/.gradle \
    --mount=type=secret,id=keystore \
    --mount=type=secret,id=keystore_password \
    --mount=type=secret,id=key_alias \
    --mount=type=secret,id=key_password \
    set -e; SIGNING=""; \
    if [ -s /run/secrets/keystore ]; then \
      base64 -d /run/secrets/keystore > /tmp/release.keystore; \
      SIGNING="-Pandroid.injected.signing.store.file=/tmp/release.keystore \
        -Pandroid.injected.signing.store.password=$(cat /run/secrets/keystore_password) \
        -Pandroid.injected.signing.key.alias=$(cat /run/secrets/key_alias) \
        -Pandroid.injected.signing.key.password=$(cat /run/secrets/key_password)"; \
    fi; \
    cd android && ./gradlew --no-daemon assembleRelease bundleRelease $SIGNING && \
    mkdir /out && cp app/build/outputs/apk/release/*.apk app/build/outputs/bundle/release/*.aab /out/ && \
    rm -f /tmp/release.keystore

FROM scratch AS mobile
COPY --from=mobile_android /out /
