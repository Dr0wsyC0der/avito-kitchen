#!/bin/sh
set -eu
export COMPOSE_PROJECT_NAME="avk-e2e-$(date +%s)-$$"
export API_PORT=${TEST_API_PORT:-18880} RESTAURANT_PORT=${TEST_STAFF_PORT:-18881}
export ORDER_TTL=8s STAFF_KEY=demo-staff SIMULATOR_REJECT_RATE=0
export SIMULATOR_ACCEPT_DELAY=100ms SIMULATOR_COOKING_DELAY=100ms SIMULATOR_DELIVERY_DELAY=100ms
trap 'docker compose --profile testing down' EXIT
docker compose --profile testing build
docker compose up -d --wait
go test -tags=e2e -count=1 -v -run TestManual ./tests/e2e
export ORDER_TTL=1m
docker compose up -d --wait --no-deps api
go test -tags=e2e -count=1 -v -run TestOutage ./tests/e2e
docker compose --profile testing up -d --no-deps simulator
go test -tags=e2e -count=1 -v -run TestSimulator ./tests/e2e
