package api

import (
	"encoding/json"
	"reflect"

	"github.com/nrcrast/idelia/internal/music"
)

// Decode reads a message from the other side. Its texts have no control
// characters then: they end up in terminals.
func Decode(b []byte, into any) error {
	if err := json.Unmarshal(b, into); err != nil {
		return err
	}
	clean(reflect.ValueOf(into))
	return nil
}

func clean(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			clean(v.Elem())
		}
	case reflect.Interface:
		if !v.IsNil() {
			x := reflect.New(v.Elem().Type()).Elem()
			x.Set(v.Elem())
			clean(x)
			v.Set(x)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				clean(f)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			clean(v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			key, x := reflect.New(k.Type()).Elem(), reflect.New(v.Type().Elem()).Elem()
			key.Set(k)
			x.Set(v.MapIndex(k))
			clean(key)
			clean(x)
			v.SetMapIndex(k, reflect.Value{})
			v.SetMapIndex(key, x)
		}
	case reflect.String:
		v.SetString(music.Printable(v.String()))
	}
}
