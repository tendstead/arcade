#!/bin/sh
set -eu

# Keep concurrent checkouts and any developer Compose stack separate.
project="arcade-check-$$"
ARCADE_TEST_PASSWORD=$(od -An -N 24 -tx1 /dev/urandom | tr -d ' \n')
export ARCADE_TEST_PASSWORD
compose() {
    docker compose --env-file /dev/null -p "$project" -f compose.check.yaml "$@"
}
trap 'compose down --volumes --rmi local --remove-orphans' EXIT
trap 'exit 1' INT TERM
compose build --build-arg "CHECK_RUN=$project-$(date +%s)"
compose up --no-build --abort-on-container-exit --exit-code-from browser
