// Package lenient decodes API responses without failing on a value whose JSON
// type does not fit its Go field.
package lenient

import (
	"bytes"
	"encoding"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

var (
	rawMessageType  = reflect.TypeOf(json.RawMessage(nil))
	numberType      = reflect.TypeOf(json.Number(""))
	unmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()

	textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
)

// Unmarshal decodes data into v (a non-nil pointer) like json.Unmarshal, except
// that a value whose JSON type does not fit its Go field is dropped, as if the
// field were absent: a pointer stays nil instead of pointing at a zero value, and
// the rest of the document still decodes. An array or map entry that does not
// fit is replaced by null, which keeps positions but is the zero value for a
// non-pointer element type. A document that is not JSON, or whose top level does
// not fit v, is still an error.
//
// The fast path is a plain json.Unmarshal; only a valid document that fails it is
// decoded a second time.
func Unmarshal(data []byte, v any) error {
	err := json.Unmarshal(data, v)
	// Any error on a valid document is about a value, not the syntax. The error's
	// type does not always say so: a failing UnmarshalJSON (a time.Time given
	// "garbage"), and through Go 1.26 a json.Number given "oops", can return its own
	// error instead of an UnmarshalTypeError.
	if err == nil || !json.Valid(data) {
		return err
	}
	var tree any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&tree) != nil {
		return err
	}
	target := reflect.ValueOf(v)
	if target.Kind() != reflect.Pointer || target.IsNil() {
		return err
	}
	clean, fits := sanitize(tree, target.Type().Elem())
	if !fits {
		return err
	}
	b, merr := json.Marshal(clean)
	if merr != nil {
		return err
	}
	target.Elem().Set(reflect.Zero(target.Type().Elem()))
	return json.Unmarshal(b, v)
}

// sanitize returns node with every value that does not fit t removed (object
// fields) or nulled (array and map entries), and whether node itself fits t.
//
// A type that decodes itself is asked first and keeps what it takes, as sent. What
// it refuses is walked by its kind (an alias-pattern struct recovers its good
// fields), and fits only when the type takes the result.
func sanitize(node any, t reflect.Type) (any, bool) {
	if node == nil {
		return nil, true // null fits anything
	}
	if t.Kind() == reflect.Pointer || !custom(t) {
		return walk(node, t)
	}
	if decodes(node, t) {
		return node, true
	}
	c, fits := walk(node, t)
	return c, fits && decodes(c, t)
}

// walk is sanitize by t's kind.
func walk(node any, t reflect.Type) (any, bool) {
	if t == rawMessageType || t.Kind() == reflect.Interface {
		return node, true
	}
	if t == numberType {
		// The tree is decoded with UseNumber: a JSON number arrives as json.Number,
		// which the String case below would drop. A string fits when encoding/json
		// would take it, as on the first decode: a quoted number literal ("12").
		switch v := node.(type) {
		case json.Number:
			return node, true
		case string:
			var n json.Number
			b, _ := json.Marshal(v)
			return node, json.Unmarshal(b, &n) == nil
		}
		return node, false
	}
	if t.Kind() == reflect.Pointer {
		return sanitize(node, t.Elem())
	}
	switch t.Kind() {
	case reflect.Bool:
		_, ok := node.(bool)
		return node, ok
	case reflect.String:
		_, ok := node.(string)
		return node, ok
	case reflect.Float32, reflect.Float64:
		// A number out of the type's range (1e400) does not fit either.
		n, ok := node.(json.Number)
		if ok {
			_, err := strconv.ParseFloat(string(n), t.Bits())
			ok = err == nil
		}
		return node, ok
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, ok := node.(json.Number)
		if ok {
			_, err := strconv.ParseInt(string(n), 10, t.Bits())
			ok = err == nil
		}
		return node, ok
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, ok := node.(json.Number)
		if ok {
			_, err := strconv.ParseUint(string(n), 10, t.Bits())
			ok = err == nil
		}
		return node, ok
	case reflect.Slice, reflect.Array:
		arr, ok := node.([]any)
		if !ok {
			return node, false
		}
		for i, e := range arr {
			if c, fits := sanitize(e, t.Elem()); fits {
				arr[i] = c
			} else {
				arr[i] = nil
			}
		}
		return arr, true
	case reflect.Map:
		obj, ok := node.(map[string]any)
		if !ok {
			return node, false
		}
		for k, e := range obj {
			if c, fits := sanitize(e, t.Elem()); fits {
				obj[k] = c
			} else {
				obj[k] = nil
			}
		}
		return obj, true
	case reflect.Struct:
		obj, ok := node.(map[string]any)
		if !ok {
			return node, false
		}
		fields := structFields(t)
		for k, e := range obj {
			ft, found := fields[k]
			if !found {
				ft, found = fields[strings.ToLower(k)]
			}
			if !found {
				continue // unknown keys are kept (a type may collect them)
			}
			if c, fits := sanitizeField(e, ft); fits {
				obj[k] = c
			} else {
				delete(obj, k)
			}
		}
		return obj, true
	}
	return node, true
}

// custom reports whether t (or *t) decodes itself, from JSON or from text.
func custom(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return t.Implements(unmarshalerType) || p.Implements(unmarshalerType) ||
		t.Implements(textUnmarshalerType) || p.Implements(textUnmarshalerType)
}

// decodes reports whether encoding/json takes node as a t.
func decodes(node any, t reflect.Type) bool {
	b, err := json.Marshal(node)
	return err == nil && json.Unmarshal(b, reflect.New(t).Interface()) == nil
}

// field is a struct field's type, and whether its tag has the "string" option.
type field struct {
	t      reflect.Type
	quoted bool
}

// sanitizeField is sanitize for a struct field. A ",string" field holds its value
// inside a JSON string, so encoding/json itself says whether the value fits.
func sanitizeField(node any, f field) (any, bool) {
	if !f.quoted || node == nil {
		return sanitize(node, f.t)
	}
	one := reflect.StructOf([]reflect.StructField{{Name: "F", Type: f.t, Tag: `json:"f,string"`}})
	return node, decodes(map[string]any{"f": node}, one)
}

var fieldCache sync.Map // reflect.Type -> map[string]field

// structFields maps each JSON name of t's fields (and its lower-case form, for
// encoding/json's case-insensitive match) to the field's type. The result is
// cached per type: a large document visits the same struct types many times.
func structFields(t reflect.Type) map[string]field {
	if m, ok := fieldCache.Load(t); ok {
		return m.(map[string]field)
	}
	m := buildStructFields(t)
	fieldCache.Store(t, m)
	return m
}

func buildStructFields(t reflect.Type) map[string]field {
	out := map[string]field{}
	addStructFields(out, t, map[reflect.Type]bool{})
	return out
}

// addStructFields adds t's own fields, then those its embedded structs promote,
// which never replace a name already taken.
func addStructFields(out map[string]field, t reflect.Type, seen map[reflect.Type]bool) {
	if seen[t] {
		return
	}
	seen[t] = true
	var embedded []reflect.Type
	add := func(name string, f field) {
		if _, taken := out[name]; !taken {
			out[name] = f
		}
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" && opts == "" {
			continue
		}
		if f.Anonymous && name == "" {
			et := f.Type
			if et.Kind() == reflect.Pointer {
				et = et.Elem()
			}
			if et.Kind() == reflect.Struct {
				embedded = append(embedded, et)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		quoted := false
		for _, o := range strings.Split(opts, ",") {
			quoted = quoted || o == "string"
		}
		out[name] = field{f.Type, quoted}
		add(strings.ToLower(name), field{f.Type, quoted})
	}
	for _, et := range embedded {
		promoted := map[string]field{}
		addStructFields(promoted, et, seen)
		for name, f := range promoted {
			add(name, f)
		}
	}
}
