import Config

config :imm_queue,
  process_on: [orders: :cloud_run]
