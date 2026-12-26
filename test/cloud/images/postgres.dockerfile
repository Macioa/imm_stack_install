# Postgres as managed clouds serve it: TLS on, with a certificate for its own address, signed by an
# authority of its own that no public list holds
FROM postgres:17-alpine AS postgres
RUN apk add --no-cache openssl
COPY --chmod=755 <<'EOF' /docker-entrypoint-initdb.d/tls.sh
#!/bin/sh
cd "$PGDATA"
names="${TLS_NAMES:-DNS:*.postgres.database.azure.com,DNS:floci-az-pg-staging-cloud-db,DNS:floci-az-pg-prod-cloud-db$(for ip in $(hostname -i); do printf ',IP:%s' "$ip"; done)}"
openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=imm-cloud-authority" \
  -keyout tls_ca.key -out tls_ca.crt
openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=imm-cloud-postgres" \
  -addext "subjectAltName=$names" -addext "basicConstraints=critical,CA:FALSE" \
  -CA tls_ca.crt -CAkey tls_ca.key -keyout tls.key -out tls_server.crt
cat tls_server.crt tls_ca.crt > tls.crt
chmod 600 tls.key
printf "ssl = on\nssl_cert_file = 'tls.crt'\nssl_key_file = 'tls.key'\n" >> postgresql.conf
EOF

# Cloud SQL's certificate names the instance, never the address clients connect to
FROM postgres AS cloud_sql
ENV TLS_NAMES=DNS:floci-local.cloud-db
