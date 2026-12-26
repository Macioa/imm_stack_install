import Config

config :my_app_web, MyAppWeb.Endpoint,
  http: [port: String.to_integer(MyApp.Settings.get("PORT", "4000"))]

config :my_app_api, MyAppApi.Endpoint,
  http: [port: String.to_integer(MyApp.Settings.get("API_PORT", "4001"))]

config :my_app_auth, MyAppAuth.Endpoint,
  http: [port: String.to_integer(MyApp.Settings.get("AUTH_PORT", "4002"))]

if prefix = MyApp.Settings.get("QUEUE_NAME_PREFIX") do
  config :imm_queue, sqs: [name_prefix: prefix]
end
