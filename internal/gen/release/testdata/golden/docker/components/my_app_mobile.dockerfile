# syntax=docker/dockerfile:1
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
