//go:build js && wasm

// Command lunar-wasm is the Lunar compiler as a WebAssembly module, for
// browsers and other JavaScript hosts. Build it with `make wasm`, load it
// with Go's wasm_exec.js, and it defines a global `lunar`:
//
//	lunar.version                         // "2.2.0"
//	lunar.compile(src, {target, declarations, hostModules, modules})
//	    // -> {ok, lua, lineMap, sourceMap, modules, diagnostics, ms, version, target}
//	lunar.hover(src, offset)              // -> {text, start, end} or null
//	lunar.complete(src, offset)           // -> [{label, kind, detail}]
//	lunar.signature(src, offset)          // -> {label, params, active} or null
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
	// guard recovers a Go panic, so a compiler bug fails one call instead
	// of killing the module: the error is logged to the console and the
	// call returns what onPanic gives (an error Result for compile, null
	// for hover and signature, [] for complete).
	guard := func(onPanic func(msg string) any, fn func(args []js.Value) any) js.Func {
		return js.FuncOf(func(this js.Value, args []js.Value) (result any) {
			defer func() {
				if r := recover(); r != nil {
					msg := "lunar: internal error: " + jsString(r)
					js.Global().Get("console").Call("error", msg)
					result = onPanic(msg)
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
	api.Set("compile", guard(func(msg string) any {
		return toJS(playground.InternalError("internal", msg))
	}, func(args []js.Value) any {
		if len(args) == 0 || args[0].Type() != js.TypeString {
			return toJS(playground.InternalError("usage", "compile(source, options): source must be a string"))
		}
		var opts playground.Options
		if len(args) > 1 {
			switch args[1].Type() {
			case js.TypeObject:
				if err := json.Unmarshal([]byte(jsJSON.Call("stringify", args[1]).String()), &opts); err != nil {
					return toJS(playground.InternalError("usage", "compile options: "+err.Error()))
				}
			case js.TypeUndefined, js.TypeNull:
			default:
				return toJS(playground.InternalError("usage", "compile(source, options): options must be an object"))
			}
		}
		return toJS(session.Compile(args[0].String(), opts))
	}))
	api.Set("hover", guard(func(string) any { return js.Null() }, func(args []js.Value) any {
		h, ok := session.Hover(str(args, 0), num(args, 1))
		if !ok {
			return js.Null()
		}
		return toJS(h)
	}))
	api.Set("complete", guard(func(string) any { return toJS([]any{}) }, func(args []js.Value) any {
		return toJS(session.Complete(str(args, 0), num(args, 1)))
	}))
	api.Set("signature", guard(func(string) any { return js.Null() }, func(args []js.Value) any {
		sig, ok := session.Signature(str(args, 0), num(args, 1))
		if !ok {
			return js.Null()
		}
		return toJS(sig)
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
