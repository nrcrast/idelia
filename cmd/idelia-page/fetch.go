//go:build js

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"syscall/js"

	"github.com/nrcrast/idelia/internal/page"
)

// here asks the browser what this page may reach. The answer changes when the
// user allows something, so it isn't kept.
func here() page.Page {
	p := page.Page{Secure: window.Get("location").Get("protocol").String() == "https:"}
	permissions := window.Get("navigator").Get("permissions")
	// Firefox has the permission as well, but blocks servers without https all
	// the same. Only where a request can name the network does it help.
	names := window.Get("Reflect").Call("has", window.Get("Request").Get("prototype"), "targetAddressSpace").Bool()
	if permissions.IsUndefined() || !names {
		return p
	}
	// Chrome had one permission first, and has two since 145.
	for _, name := range []string{"local-network", "local-network-access"} {
		s, err := await(permissions.Call("query", object.Call("fromEntries", []any{[]any{"name", name}})))
		if err != nil {
			continue // it doesn't know that one
		}
		switch s.Get("state").String() {
		case "granted":
			p.Access = page.Granted
		case "denied":
			p.Access = page.Denied
		default:
			p.Access = page.Ask
		}
		return p
	}
	return p
}

// options returns fetch's options for an address.
func options(address string, signal js.Value) js.Value {
	o := object.New()
	o.Set("credentials", "omit")
	o.Set("signal", signal)
	if space := here().Space(address); space != "" {
		o.Set("targetAddressSpace", space)
	}
	return o
}

// transport asks servers through the browser's fetch. Go's own does as well,
// but can't say that an address is at home.
type transport struct{}

func (transport) RoundTrip(r *http.Request) (*http.Response, error) {
	signal, done := aborting(r.Context())
	defer done()
	address := r.URL.String()
	o := options(address, signal)
	o.Set("method", r.Method)
	if r.Method != http.MethodGet {
		o.Set("redirect", "error") // what is sent is for this address only
	}
	h := object.New()
	for name, vs := range r.Header {
		if name != "User-Agent" { // the browser has its own
			h.Set(name, vs[0])
		}
	}
	o.Set("headers", h)
	if r.Body != nil {
		b, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if err != nil {
			return nil, err
		}
		o.Set("body", toJS(b))
	}
	resp, err := await(window.Call("fetch", address, o))
	if err != nil {
		return nil, unreached(r.Context(), address, err)
	}
	buffer, err := await(resp.Call("arrayBuffer"))
	if err != nil {
		return nil, unreached(r.Context(), address, err)
	}
	body := make([]byte, buffer.Get("byteLength").Int())
	js.CopyBytesToGo(body, bytesJ.New(buffer))
	head := http.Header{}
	if kind := resp.Get("headers").Call("get", "Content-Type"); kind.Type() == js.TypeString {
		head.Set("Content-Type", kind.String())
	}
	code := resp.Get("status").Int()
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: head, Request: r,
		Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), ProtoMajor: 1, ProtoMinor: 1}, nil
}

// unreached explains why fetch failed as well as it can be known: the browser
// tells a page nothing about it.
func unreached(ctx context.Context, address string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if here().Access == page.Denied {
		return errors.New("perhaps because you didn't allow this page to use your network; change that beside the page's address")
	}
	return errors.New("it is off, the address is wrong, or it doesn't allow other sites, as with a login page in front of it")
}

func toJS(b []byte) js.Value {
	v := bytesJ.New(len(b))
	js.CopyBytesToJS(v, b)
	return v
}

// download gets a file as a whole, and calls more whenever a part has come.
func download(ctx context.Context, address string, more func()) (js.Value, error) {
	signal, done := aborting(ctx)
	defer done()
	resp, err := await(window.Call("fetch", address, options(address, signal)))
	if err != nil {
		return js.Undefined(), unreached(ctx, address, err)
	}
	if !resp.Get("ok").Bool() {
		return js.Undefined(), errors.New("the server answered " + http.StatusText(resp.Get("status").Int()))
	}
	reader, parts := resp.Get("body").Call("getReader"), window.Get("Array").New()
	for {
		part, err := await(reader.Call("read"))
		if err != nil {
			return js.Undefined(), unreached(ctx, address, err)
		}
		if part.Get("done").Bool() {
			break
		}
		parts.Call("push", part.Get("value"))
		more()
	}
	return window.Get("Blob").New(parts), nil
}
