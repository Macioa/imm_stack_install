import Config

# Components: run together with `mix phx.server`, or released alone with `mix release <name>`
config :imm_release_manager,
  components: [
    web: :my_app_web,
    api: :my_app_api,
    auth: :my_app_auth,
    ui: :my_app_ui,
    db: {:my_app_db, db: []},
    auth_db: {:my_app_auth_db, db: [:vector, :time_series]},
    orders_queue: :my_app_orders_queue,
    order_worker: :my_app_order_worker,
    mobile: {:my_app_mobile, mobile: [:android, :ios]}
  ]

config :imm_dep_manager,
  packages: [
    my_app: [
      {:jason, "~> 1.2"}
    ]
  ]

config :imm_queue,
  queues_and_streams: [
    [
      id: "orders",
      type: :queue,
      handler: :sqs,
      max_concurrency: 7,
      workers: [MyAppOrderWorker]
    ]
  ]
