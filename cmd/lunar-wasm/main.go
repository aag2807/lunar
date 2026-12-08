//go:build js && wasm

// Command lunar-wasm is the Lunar compiler as a WebAssembly module, for
// browsers and other JavaScript hosts. Build it with `make wasm`, load it
// with Go's wasm_exec.js, and it defines a global `lunar`:
//
//	lunar.version                         // "2.2.0"
//	lunar.compile(src, {target, declarations, hostModules})
//	    // -> {ok, lua, lineMap, sourceMap, modules, diagnostics, ms, version, target}
//	lunar.hover(src, offset)              // -> {text, start, end} or null
//	lunar.complete(src, offset)           // -> [{label, kind, detail}]
//
// Offsets and columns are JavaScript string indices (UTF-16 units); lines
// count from 1. Nothing touches a file system: the script is compiled in
// memory (internal/playground). Results are plain objects, built from JSON.
package main

import (
	"encoding/json"
	"syscall/js"

	"lunar/internal/playground"
	"lunar/internal/version"
)

var session playground.Session

func main() {
	jsJSON := js.Global().Get("JSON")
	toJS := func(v any) js.Value {
		data, err := json.Marshal(v)
		if err != nil {
			return js.Null()
		}
		return jsJSON.Call("parse", string(data))
	}
	// guard turns a Go panic into a thrown JavaScript Error, so a compiler
	// bug fails one call instead of killing the module.
	guard := func(fn func(args []js.Value) any) js.Func {
		return js.FuncOf(func(this js.Value, args []js.Value) (result any) {
			defer func() {
				if r := recover(); r != nil {
					result = js.Global().Get("Error").New("lunar: internal error: " + jsString(r))
					js.Global().Get("console").Call("error", result)
					result = js.Null()
				}
			}()
			return fn(args)
		})
	}
	str := func(args []js.Value, i int) string {
		if i < len(args) && args[i].Type() == js.TypeString {
			return args[i].String()
		}
		return ""
	}
	num := func(args []js.Value, i int) int {
		if i < len(args) && args[i].Type() == js.TypeNumber {
			return args[i].Int()
		}
		return 0
	}

	api := js.Global().Get("Object").New()
	api.Set("version", version.Version)
	api.Set("compile", guard(func(args []js.Value) any {
		var opts playground.Options
		if len(args) > 1 && args[1].Type() == js.TypeObject {
			_ = json.Unmarshal([]byte(jsJSON.Call("stringify", args[1]).String()), &opts)
		}
		return toJS(session.Compile(str(args, 0), opts))
	}))
	api.Set("hover", guard(func(args []js.Value) any {
		h, ok := session.Hover(str(args, 0), num(args, 1))
		if !ok {
			return js.Null()
		}
		return toJS(h)
	}))
	api.Set("complete", guard(func(args []js.Value) any {
		return toJS(session.Complete(str(args, 0), num(args, 1)))
	}))
	js.Global().Set("lunar", api)

	// Tell the host the API is ready, then keep the module alive.
	if ready := js.Global().Get("__lunarReady"); ready.Type() == js.TypeFunction {
		ready.Invoke(api)
	}
	select {}
}

func jsString(v any) string {
	switch x := v.(type) {
	case error:
		return x.Error()
	case string:
		return x
	}
	data, _ := json.Marshal(v)
	return string(data)
}
