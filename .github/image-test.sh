#!/bin/sh
# Tries an image of the server: pair, sync, start again, sync with the same key.
set -eu
image=$1
at=http://127.0.0.1:4534/api
docker volume create idelia-test >/dev/null
trap 'docker logs idelia-test || true; docker rm -f idelia-test >/dev/null; docker volume rm idelia-test >/dev/null' EXIT
docker run -d --name idelia-test --read-only --cap-drop ALL -p 127.0.0.1:4534:4534 -v idelia-test:/data "$image" >/dev/null
up() {
	for _ in $(seq 50); do
		curl -fs $at/health >/dev/null && return
		sleep 0.2
	done
	echo "it doesn't answer" >&2
	exit 1
}
up
code=$(docker exec idelia-test idelia pair | head -n 1)
key=$(curl -fsS $at/pair -d "{\"code\":\"$code\",\"name\":\"test\"}" | jq -er .key)
sync() { curl -fsS $at/sync -H "Authorization: Bearer $key" -d "$1"; }
sync '{"version":1,"changes":[{"id":"a","at":"2026-12-30T10:00:00Z","do":"wish","wish":{"Artist":"Ann","Album":"One"}}]}' | jq -e '.done == ["a"]'
before=$(date +%s)
docker restart idelia-test >/dev/null
[ $(($(date +%s) - before)) -lt 9 ] || { echo "it doesn't stop by itself" >&2; exit 1; }
up
sync '{"version":1,"changes":[]}' | jq -e '.shared.Reactions.Wishes[0].Artist == "Ann"'
[ "$(curl -s -o /dev/null -w '%{http_code}' $at/devices)" = 401 ]
# The web player is there, and nobody gets music without a key.
page=http://127.0.0.1:4534
curl -fsS $page/ | grep -q '<title>idelia'
[ "$(curl -fsS -o /dev/null -w '%{content_type}' -H 'Accept-Encoding: gzip' $page/idelia.wasm)" = application/wasm ]
[ "$(curl -s -o /dev/null -w '%{http_code}' "$page/rest/stream.view?id=1&u=x")" = 401 ]
# A program that fetches music, as in docs/fetchers.md.
code=$(docker exec idelia-test idelia pair --fetcher | head -n 1)
robot=$(curl -fsS $at/pair -d "{\"code\":\"$code\",\"name\":\"robot\",\"fetcher\":true}" | jq -er .key)
curl -fsS -X PUT $at/fetched -H "Authorization: Bearer $robot" -d '{"items":[{"artist":"Ann","album":"One","state":"not-found","why":"no"}]}'
sync '{"version":1,"changes":[]}' | jq -e '.fetched[0].state == "not-found"'
[ "$(curl -s -o /dev/null -w '%{http_code}' $at/devices -H "Authorization: Bearer $robot")" = 403 ]
