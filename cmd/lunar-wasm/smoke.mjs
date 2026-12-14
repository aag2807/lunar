// Parity check for the WebAssembly build: every example under
// examples/features is compiled by dist/lunar.wasm (in memory, through the
// JavaScript API) and by the native dist/lunar, and the Lua must be the
// same byte for byte, for both targets. Where a Lua interpreter is on the
// PATH the wasm's Lua is also run, and the examples assert their own
// results. Run with `make test-wasm`.
import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, readdirSync, writeFileSync, copyFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const dist = join(repo, "dist");
const examples = join(repo, "examples", "features");
const lunarBin = join(dist, process.platform === "win32" ? "lunar.exe" : "lunar");

await import(pathToFileURL(join(dist, "wasm_exec.js")).href);
// Go's runtime takes globalThis.fs once, at start: a recording proxy goes in
// now, and records only while `watchFs` is set, around one compile below.
const fsCalls = [];
let watchFs = false;
const realFs = globalThis.fs;
globalThis.fs = new Proxy(realFs, {
  get: (t, k) => {
    if (watchFs) fsCalls.push(String(k));
    return t[k];
  },
});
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
  // A single in-memory script cannot import or require its sibling files.
  if (/from\s+["']\.\.?\//.test(src) || /require\s*\(?\s*["']mod\./.test(src)) {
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
      execFileSync(lunarBin, ["--target", target, join(dir, "main.lunar"), "-o", join(dir, "main.lua")], { stdio: "pipe" });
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
        mkdirSync(dirname(out), { recursive: true });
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
const callSrc = "function pair(a: number, b: string): string\n    return b\nend\npair(1, ";
const sig = lunar.signature(callSrc, callSrc.length);
if (!sig || !sig.label.includes("pair(") || sig.active !== 1 || sig.params[1] !== "b: string") fail("signature: " + JSON.stringify(sig));
if (lunar.signature("local x = 1", 11) !== null) fail("signature outside a call should be null");
// Modules: importable, checked, not compiled.
const withH = lunar.compile('import { h } from "h"\nlocal s: string = h("div")\n', {
  modules: { "h.lunar": "export function h(tag: string): string\n    return tag\nend\n" },
});
if (!withH.ok || Object.keys(withH.modules).length) fail("modules: " + JSON.stringify(withH.diagnostics));
// A required module that returns a class: the class is a checked type.
const thing = { "data/thing.lunar": "class Thing\n    size: number = 1\nend\n\nreturn Thing\n" };
const reqSrc = 'local Thing = require("data.thing")\nclass Holder\n    take(t: Thing): number\n        return t.size\n    end\nend\n';
const required = lunar.compile(reqSrc, { modules: thing });
if (!required.ok) fail("required class: " + JSON.stringify(required.diagnostics));
const misused = lunar.compile(reqSrc + "local n = Holder():take(\"x\")\n", { modules: thing });
if (misused.ok || !misused.diagnostics.some((d) => d.message.includes("Thing"))) fail("required class misuse: " + JSON.stringify(misused.diagnostics));
// Bad input comes back as a diagnostic, not a thrown error or null.
const usage = lunar.compile(42);
if (!usage || usage.ok || usage.diagnostics[0].code !== "usage") fail("compile(42): " + JSON.stringify(usage));
const badOpts = lunar.compile("print(1)", { target: 5 });
if (!badOpts || badOpts.ok || badOpts.diagnostics[0].code !== "usage") fail("bad options: " + JSON.stringify(badOpts));
// An unresolved import must not reach for a file system, even a real one.
watchFs = true;
lunar.compile('import { x } from "./other"\nprint(x)\n', {});
watchFs = false;
const touched = fsCalls.filter((k) => !["constants", "writeSync", "write"].includes(k));
if (touched.length) fail("file system touched: " + touched.join(", "));
// ${#xs} is a length, not a "#!" line.
if (!lunar.compile("local xs = { 1 }\nlocal s = `${#xs}`\n", {}).ok) fail("template with #");
// A module may not stand in for the script or the host declarations.
const clash = lunar.compile("print(1)\n", { modules: { main: "x" } });
if (clash.ok || clash.diagnostics[0].code !== "usage") fail("module named main: " + JSON.stringify(clash.diagnostics));
const notObject = lunar.compile("print(1)\n", "lua54");
if (notObject.ok || notObject.diagnostics[0].code !== "usage") fail("string options: " + JSON.stringify(notObject.diagnostics));

rmSync(work, { recursive: true, force: true });
console.log(`${compared} compiles identical to native, ${ran} run under Lua, version ${lunar.version}`);
if (failures) {
  console.error(`${failures} failure(s)`);
  process.exit(1);
}
process.exit(0);
