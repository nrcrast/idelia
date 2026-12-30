//go:build js

package main

import (
	"context"
	"errors"
	"syscall/js"
)

var (
	window = js.Global()
	object = window.Get("Object")
	bytesJ = window.Get("Uint8Array")
)

// failure is what a promise failed with.
type failure struct{ name, text string }

func (f failure) Error() string { return f.text }

// await waits for a promise. It must not be called while the browser waits
// for Go, that is in a js.Func.
func await(promise js.Value) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	got := make(chan result, 1)
	good := js.FuncOf(func(_ js.Value, args []js.Value) any {
		v := js.Undefined()
		if len(args) > 0 {
			v = args[0]
		}
		got <- result{v, nil}
		return nil
	})
	bad := js.FuncOf(func(_ js.Value, args []js.Value) any {
		err := failure{"Error", "it failed"}
		if len(args) > 0 && args[0].Type() == js.TypeObject {
			err = failure{args[0].Get("name").String(), args[0].Get("message").String()}
		}
		got <- result{js.Undefined(), err}
		return nil
	})
	defer good.Release()
	defer bad.Release()
	promise.Call("then", good, bad)
	r := <-got
	return r.v, r.err
}

// aborting returns a signal for fetch that ends with ctx, and a function that
// must be called afterwards.
func aborting(ctx context.Context) (signal js.Value, done func()) {
	c := window.Get("AbortController").New()
	stop := context.AfterFunc(ctx, func() { c.Call("abort") })
	return c.Get("signal"), func() { stop() }
}

var errClosed = errors.New("closed")
