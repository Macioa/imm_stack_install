# syntax=docker/dockerfile:1
# Shared Mailpit (Alpine): web UI and send API on 8025, SMTP on 1025. Dev only.
FROM axllent/mailpit:v1.34.0 AS mailpit
