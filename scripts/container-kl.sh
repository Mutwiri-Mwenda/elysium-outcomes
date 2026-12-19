#!/bin/sh
set -eu
image=kataret-kl:check
docker build -t "$image" .
test "$(docker image inspect --format '{{.Config.User}}' "$image")" = 10001:10001
if docker run --rm "$image" -testnet-plan bad; then exit 1; fi
id=$(docker run -d --read-only --memory 512m --cpus 1 -e TESTNET_APPROVED=true -e PORT=8095 -v /data -p 127.0.0.1:8095:8095 "$image")
trap 'docker stop -t 20 "$id" >/dev/null; docker rm -v "$id" >/dev/null' EXIT
for i in $(seq 1 20); do
  if curl -fsS http://127.0.0.1:8095/readyz; then break; fi
  sleep 1
done
sh scripts/check-public.sh
docker stop -t 20 "$id"
test "$(docker inspect --format '{{.State.ExitCode}}' "$id")" = 0
echo 'Clean shutdown'
