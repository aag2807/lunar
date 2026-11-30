#!/bin/sh
# Benchmarks lunar/json (Spec A, section 9) on lua5.3 and lua5.4 against
# lunajson and rxi/json.lua, downloaded here at pinned commits, never
# vendored. Needs Go, curl, tar and the simdjson-data submodule
# (git submodule update --init external/simdjson-data).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
corpus="$repo/external/simdjson-data/jsonexamples"
[ -f "$corpus/twitter.json" ] || { echo "no $corpus: git submodule update --init external/simdjson-data" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The comparators, each in a folder of its own.
LUNAJSON=f22fd69bffd11d089a74c711ed557421aef5d306
RXI=dbf4b2dd2eb7c23be2773c89eb059dadd6436f94
mkdir -p "$work/comp/lunajson" "$work/comp/rxi"
curl -fsSL "https://github.com/grafi-tt/lunajson/archive/$LUNAJSON.tar.gz" | tar -xz -C "$work/comp/lunajson" --strip-components=1
curl -fsSL -o "$work/comp/rxi/json.lua" "https://raw.githubusercontent.com/rxi/json.lua/$RXI/json.lua"

# The synthetic save, compiled with lunar/json and lunar/schema.
(cd "$repo" && go build -o "$work/lunar" ./cmd/lunar)
for lua in ${LUNAR_LUA_BINS:-lua5.3 lua5.4}; do
    target=lua$("$lua" -e 'io.write((_VERSION:gsub("%D", "")))')
    mkdir -p "$work/$target/src"
    cp "$here/save.lunar" "$work/$target/src/save.lunar"
    printf '{"outDir": "../out", "target": "%s"}\n' "$target" > "$work/$target/src/lunar.config.json"
    (cd "$work/$target/src" && "$work/lunar" build >/dev/null)
    "$lua" "$here/bench.lua" "$work/$target/out" "$work/comp" "$corpus"
    echo
done
