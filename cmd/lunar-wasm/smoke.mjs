// Parity check for the WebAssembly build: every example under
// examples/features is compiled by dist/lunar.wasm (in memory, through the
// JavaScript API) and by the native dist/lunar, and the Lua must be the
// same byte for byte, for both targets. Where a Lua interpreter is on the
// PATH the wasm's Lua is also run, and the examples assert their own
// results. Run with `make test-wasm`.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, readdirSync, writeFileSync, copyFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const dist = join(repo, "dist");
const examples = join(repo, "examples", "features");

await import(pathToFileURL(join(dist, "wasm_exec.js")).href);
const lunar = await new Promise((resolve, reject) => {
  globalThis.__lunarReady = resolve;
  const go = new globalThis.Go();
  WebAssembly.instantiate(readFileSync(join(dist, "lunar.wasm")), go.importObject)
    .then(({ instance }) => go.run(instance))
    .catch(reject);
});

const which = (bin) => {
  try {
    execFileSync(bin, ["-v"], { stdio: "ignore" });
    return bin;
  } catch {
    return null;
  }
};
const luaFor = { lua53: which("lua5.3"), lua54: which("lua5.4") };

const work = mkdtempSync(join(tmpdir(), "lunar-wasm-smoke-"));
let failures = 0;
let compared = 0;
let ran = 0;
const fail = (msg) => {
  failures++;
  console.error("FAIL " + msg);
};

const files = readdirSync(examples).filter((f) => f.endsWith(".lunar")).sort();
for (const file of files) {
  const src = readFileSync(join(examples, file), "utf8");
  // A single in-memory script cannot import its sibling files.
  if (/from\s+["']\.\.?\//.test(src)) {
    console.log(`skip ${file} (imports a sibling file)`);
    continue;
  }
  for (const target of ["lua53", "lua54"]) {
    const res = lunar.compile(src, { target });
    // The native compile sees the same file name the wasm uses, since a
    // field decorator's info carries it.
    const dir = mkdtempSync(join(work, "case-"));
    copyFileSync(join(examples, file), join(dir, "main.lunar"));
    let native = null;
    let nativeError = null;
    try {
      execFileSync(join(dist, "lunar"), ["--target", target, join(dir, "main.lunar"), "-o", join(dir, "main.lua")], { stdio: "pipe" });
      native = readFileSync(join(dir, "main.lua"), "utf8");
    } catch (e) {
      nativeError = String(e.stdout || e.message);
    }
    if (native === null) {
      if (res.ok) fail(`${file} ${target}: native failed but wasm compiled\n${nativeError}`);
      continue;
    }
    if (!res.ok) {
      fail(`${file} ${target}: wasm failed: ${JSON.stringify(res.diagnostics)}`);
      continue;
    }
    if (res.lua !== native) {
      fail(`${file} ${target}: Lua differs from the native compiler`);
      continue;
    }
    if (res.lineMap.length !== res.lua.split("\n").length) {
      fail(`${file} ${target}: lineMap has ${res.lineMap.length} entries for ${res.lua.split("\n").length} lines`);
    }
    compared++;
    const lua = luaFor[target];
    if (lua) {
      for (const [rel, code] of Object.entries(res.modules)) {
        const out = join(dir, rel);
        execFileSync("mkdir", ["-p", dirname(out)]);
        writeFileSync(out, code);
      }
      writeFileSync(join(dir, "main.lua"), res.lua);
      try {
        execFileSync(lua, ["main.lua"], { cwd: dir, stdio: "pipe" });
        ran++;
      } catch (e) {
        fail(`${file} ${target}: running under ${lua} failed\n${e.stderr}`);
      }
    }
  }
}

// Diagnostics: a type error is positioned in UTF-16 columns.
const bad = lunar.compile('local s = "é"\nlocal n: number = s\n', {});
if (bad.ok || !bad.diagnostics.length || bad.diagnostics[0].line !== 2) {
  fail("type error not reported on line 2: " + JSON.stringify(bad.diagnostics));
}
const hover = lunar.hover("local count: number = 1\nprint(count)\n", 30);
if (!hover || !hover.text.includes("number")) fail("hover: " + JSON.stringify(hover));
const items = lunar.complete("local cart = { total = 1 }\nlocal c = ca", 38);
if (!items.some((i) => i.label === "cart")) fail("complete: " + JSON.stringify(items));

rmSync(work, { recursive: true, force: true });
console.log(`${compared} compiles identical to native, ${ran} run under Lua, version ${lunar.version}`);
if (failures) {
  console.error(`${failures} failure(s)`);
  process.exit(1);
}
process.exit(0);
