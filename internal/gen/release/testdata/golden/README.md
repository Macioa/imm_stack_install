# MyApp

Intro text.

<!-- immutable:apps -->
## Structure

| App | What it is | Repository |
|---|---|---|
| `apps/my_app/` | Domain Lib (Elixir + TS) | `my_app_lib` |
| `apps/my_app_web/` | Phoenix API | `my_app_web` |
| `apps/my_app_api/` | Phoenix API | `my_app_api` |
| `apps/my_app_auth/` | Auth API (accounts, sessions, OAuth) | `my_app_auth` |
| `apps/my_app_ui/` | React/TypeScript frontend | `my_app_ui` |
| `apps/my_app_db/` | Database (Ecto repo and migrations) | `my_app_db` |
| `apps/my_app_auth_db/` | Database (Ecto repo and migrations) | `my_app_auth_db` |
| `apps/my_app_orders_queue/` | Queue | `my_app_orders_queue` |
| `apps/my_app_order_worker/` | Worker | `my_app_order_worker` |
| `apps/my_app_mobile/` | Expo mobile app | `my_app_mobile` |

## Repositories

The umbrella holds each app as its own repository: `my_app_umbrella`.
Set a git domain (`immutable -settings gitDom: github.com/my_org`) to link them.

## Settings

`MyApp.Settings` loads every setting and secret as the app starts, into memory only. Nothing is
compiled in, so a changed value needs a restart, not a rebuild, and any new name works at once.

| `APP_ENV` | Read from | Without Infisical |
|---|---|---|
| `prod` | Infisical only | The app exits with status 1 |
| anything else (default `local`) | Infisical, then env vars, then `.env` and `config/<env>/` files; the last one wins | A warning |

Dev logs in to Infisical with `mix infisical.pull`. Every other env gets the login as env vars:
`INFISICAL_PROJECT_ID`, `INFISICAL_ENV`, `INFISICAL_CLIENT_ID` and `INFISICAL_CLIENT_SECRET` (or
`INFISICAL_TOKEN`), and `INFISICAL_SITE_URL` for a self-hosted Infisical. For Docker put them in
`docker/.env.local`, which git ignores; `docker/.env` is committed.

## Prod secrets

With `APP_ENV=prod` env vars are ignored, so all of these come from the Infisical project's `prod`
environment, where every component reads the same values. No values are written here: generate each
one for prod.

| Key | Generate with | Used for |
|---|---|---|
| `SECRET_KEY_BASE` | `mix phx.gen.secret` | Signs and encrypts Phoenix sessions |
| `API_TOKEN_SIGNING_SEED` | `elixir -e "IO.puts Base.url_encode64(:crypto.strong_rand_bytes(32), padding: false)"` | Signs API access tokens (32 bytes in url-safe base64) |
| `OAUTH_TOKEN_KEY` | `openssl rand -base64 32` | Encrypts stored OAuth tokens; replacing it makes them unreadable |
| `<NAME>_DATABASE_HOST`, `_USER`, `_PASSWORD`, `_SSL` | The database server, or `immutable -release`'s AWS and GCP Terraform, which writes them | Reaching each database; `DATABASE_<OPTION>` is shared by all |
| `ASSET_BUCKET`, `AWS_REGION` | A private S3 bucket and its region | Files kept by `MyApp.AssetStream`. Unset, they stay on each server's own disk |
| `CORS_ORIGINS` | The UIs' origins, comma-separated | Browser requests from those origins |
| `CLUSTER_HOSTS` | The nodes, comma-separated | Clustering, when there is more than one node |
| `<UI>_URL` | Each UI's public address | Redirects to a UI on its own server |
| `TRUSTED_PROXIES`, `CLIENT_IP_HEADER` | The load balancer's addresses and header | Real client IPs: no platform is detected in prod |
<!-- /immutable:apps -->

Outro text.
