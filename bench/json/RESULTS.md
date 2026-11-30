# lunar/json benchmarks

`bench/json/run.sh` times `lunar/json` against
[lunajson](https://github.com/grafi-tt/lunajson) and
[rxi/json.lua](https://github.com/rxi/json.lua) (downloaded at pinned
commits, never vendored) on simdjson-data's `twitter.json` (0.6 MB),
`citm_catalog.json` (1.7 MB) and `canada.json` (2.3 MB), plus a synthetic
save of nested `@serializable` objects (0.8 MB: an inventory, a flags map,
2,000 world objects). Each case runs 5 times to warm up, then 20 timed; the
median is reported, with MB/s and the memory one run allocates. CI's `bench`
workflow runs it weekly and on demand, and keeps the output as an artifact.

## Results against Spec A's targets (PUC Lua 5.4, November 2026)

Ratios are lunar's time over the other's, from several runs on one machine,
whose timings vary by about 10-20% run to run.

| Target | Result | |
|---|---|---|
| decode within 1.25x of lunajson | twitter 1.65-1.72x, citm 1.52-1.63x, canada 0.98-1.43x | **missed** |
| decode at least 1.5x faster than rxi on twitter | 1.7-1.9x faster | met |
| encode within 1.25x of lunajson | twitter 1.11-1.20x, citm 1.05-1.56x, canada 2.1-2.3x | **missed on canada**, met on twitter, borderline on citm |
| typed load within 2x of plain decode | 1.6-1.9x | met |

The first CI run (GitHub's `ubuntu-latest`, 30 November 2026), lunar's time
over lunajson's, Lua 5.3 / 5.4:

| | twitter | citm_catalog | canada |
|---|---|---|---|
| decode | 1.73x / 1.77x | 1.80x / 1.76x | 1.46x / 1.49x |
| encode | 1.09x / 1.19x | 1.08x / 1.11x | 2.12x / 2.13x |

Decode is 2.1-2.2x faster than rxi on twitter there, and typed load 1.6x
plain decode.

## Why the misses, from profiling

Profiled with a debug-hook sampler and timings of the parts.

- **Decode.** The structure now matches lunajson's (one `match` for the
  space and comma between values, one `find` per plain string, one `match`
  per number), and the container markers cost nothing measurable. What is
  left is work lunajson does not do: lunar/json checks the whole text is
  UTF-8 (lunajson does not check it at all), refuses every form the RFC
  refuses (leading zeros, `1.`, raw control characters), keeps the depth
  limit with an explicit stack instead of recursion, and reports line and
  column. A string's end is found with a character-class pattern, which is
  what catches control characters in the same call; splitting it into plain
  `find`s, as lunajson does, made decoding slower, as the cost here is the
  number of calls, not the bytes scanned.
- **Encode, canada.json.** canada.json is 2.3 MB of coordinates that need 17
  digits to read back exactly. The spec writes a float with `%.14g` and only
  when that does not read back with `%.17g`, so most floats look as they
  were written (`0.1`, not `0.10000000000000001`); for these coordinates that
  is two formats and a parse each. lunajson writes every float with one
  `%.17g`. Writing `%.17g` always would meet the target and make every float
  noisy; the owner chose short floats (30 November 2026), as game data is
  rarely float-heavy.
