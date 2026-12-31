#!/usr/bin/env bash
#
# Ставит или обновляет мониторинг Flat Match. Запускается на сервере, его зовёт
# scripts/deploy.sh после каждой выкатки; повторный запуск ничего не портит.
#
# Графики показывает Grafana соседа, para-replik. В его папку кладём только свои
# файлы с именем flatmatch и ничего там не меняем. Источники данных Grafana читает
# при запуске, поэтому перезапускаем её, но лишь когда они изменились. Не поднялась —
# убираем своё и возвращаем как было.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

GRAFANA="${GRAFANA:-para-replik-grafana-1}"
PROVISIONING="${PROVISIONING:-/opt/para-replik/monitoring/provisioning}"
export FLATMATCH_DB="${FLATMATCH_DB:-flatmatch-postgres-1}"
export APP_NETWORK="${APP_NETWORK:-flatmatch_default}" GRAFANA_NETWORK="${GRAFANA_NETWORK:-para-replik_observe}"

if ! docker network inspect "$GRAFANA_NETWORK" >/dev/null 2>&1 || ! docker inspect "$GRAFANA" >/dev/null 2>&1 || [ ! -d "$PROVISIONING" ]; then
  echo "Grafana соседа не нашлась, графики пропускаю"
  exit 0
fi

umask 077
[ -s .env ] || printf 'STATS_PASSWORD=%s\n' "$(openssl rand -hex 24)" >.env
# shellcheck disable=SC1091
. ./.env

sql() { docker exec -i "$FLATMATCH_DB" sh -c 'psql -X -q -tA -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"'; }
for _ in $(seq 30); do # схему создаёт приложение при запуске
  [ "$(echo "SELECT count(*) FROM pg_namespace WHERE nspname = 'stats'" | sql)" = 1 ] && break
  sleep 2
done
sql <<SQL
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'flatmatch_dash') THEN CREATE ROLE flatmatch_dash; END IF;
END \$\$;
ALTER ROLE flatmatch_dash LOGIN PASSWORD '$STATS_PASSWORD' CONNECTION LIMIT 8;
ALTER ROLE flatmatch_dash SET default_transaction_read_only = on;
ALTER ROLE flatmatch_dash SET statement_timeout = '5s';
GRANT USAGE ON SCHEMA stats TO flatmatch_dash;
GRANT SELECT ON ALL TABLES IN SCHEMA stats TO flatmatch_dash;
SQL

PROMETHEUS_CONFIG="$(sha256sum prometheus/prometheus.yml | cut -c1-12)"
export PROMETHEUS_CONFIG
docker compose up -d --build --quiet-pull

healthy() {
  for _ in $(seq 40); do
    docker exec "$GRAFANA" sh -c 'if [ -S /run/pair/grafana.sock ]; then curl -s -m 3 --unix-socket /run/pair/grafana.sock http://localhost/api/health; else curl -s -m 3 http://localhost:3000/api/health; fi' 2>/dev/null \
      | grep -q '"database": *"ok"' && return 0
    sleep 2
  done
  return 1
}
healthy || { echo "Grafana соседа не отвечает ещё до наших изменений, не трогаю её" >&2; exit 1; }

reachable() {
  for _ in $(seq 20); do
    # 6 и 7 у curl — «нет такого адреса» и «не пускают», остальное значит, что дозвонились
    docker exec "$GRAFANA" sh -c 'curl -sf -m 3 http://flatmatch-prometheus:9090/-/ready >/dev/null || exit 1
      curl -s -m 2 telnet://flatmatch-db:5432 </dev/null >/dev/null 2>&1; case $? in 6 | 7) exit 1 ;; esac' \
      && [ "$(docker compose ps --status running -q | wc -l)" -eq 2 ] && return 0
    sleep 2
  done
  return 1
}
reachable || { echo "Grafana не видит наши данные: docker compose -p flatmatch-monitoring logs" >&2; exit 1; }

changed=0
put() { cmp -s "$1" "$2" || { install -m 0640 "$1" "$2"; changed=1; }; }
rendered="$(mktemp)"
trap 'rm -f "$rendered"' EXIT
sed "s/__STATS_PASSWORD__/$STATS_PASSWORD/" grafana/datasources.yaml >"$rendered"

install -d -m 0750 "$PROVISIONING/flatmatch"
install -m 0640 grafana/product.json grafana/service.json "$PROVISIONING/flatmatch/"
put "$rendered" "$PROVISIONING/datasources/flatmatch.yaml"
put grafana/dashboards.yaml "$PROVISIONING/dashboards/flatmatch.yaml"

if [ "$changed" = 1 ]; then
  docker restart "$GRAFANA" >/dev/null
  if ! healthy; then
    rm -rf "$PROVISIONING/flatmatch" "$PROVISIONING/datasources/flatmatch.yaml" "$PROVISIONING/dashboards/flatmatch.yaml"
    docker restart "$GRAFANA" >/dev/null
    healthy && echo "Grafana не приняла наши настройки: убрал их, она снова работает" >&2 \
      || echo "Grafana соседа не поднимается даже без наших файлов: docker logs $GRAFANA" >&2
    exit 1
  fi
fi
echo "графики: https://grafana.parareplik.ru/d/flatmatch-product/ и /d/flatmatch-service/"
