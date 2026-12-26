import Config

config :imm_queue,
  process_on: [orders: :container_app]
