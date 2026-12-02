// Package ojson reads and writes JSON keeping key order, like JSON.parse/JSON.stringify.
package ojson

import (
	"bytes"
	"encoding/json"
)

// ordered is a JSON object that keeps key order.
type KV struct {
	K string
	V any
}
type Object []KV

func (o *Object) Set(k, v string) { o.SetRaw(k, v) }

func (o *Object) SetRaw(k string, v any) {
	for i := range *o {
		if (*o)[i].K == k {
			(*o)[i].V = v
			return
		}
	}
	*o = append(*o, KV{k, v})
}

func (o Object) Keys() []string {
	out := []string{}
	for _, e := range o {
		out = append(out, e.K)
	}
	return out
}

func (o Object) Obj(k string) Object {
	for _, e := range o {
		if v, ok := e.V.(Object); ok && e.K == k {
			return append(Object{}, v...)
		}
	}
	return Object{}
}

// Parse reads JSON keeping key order at every level.
func Parse(raw []byte) (Object, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	o, _ := v.(Object)
	return o, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := Object{}
			for dec.More() {
				kt, _ := dec.Token()
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, KV{kt.(string), v})
			}
			_, _ = dec.Token()
			return o, nil
		case '[':
			list := []any{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, _ = dec.Token()
			return list, nil
		}
	}
	return tok, nil
}

// Marshal writes like JSON.stringify(v, null, 2).
func (o Object) Marshal() []byte {
	var b bytes.Buffer
	writeValue(&b, o, "")
	return b.Bytes()
}

func writeValue(b *bytes.Buffer, v any, indent string) {
	in := indent + "  "
	switch t := v.(type) {
	case Object:
		if len(t) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{\n")
		for i, e := range t {
			key, _ := json.Marshal(e.K)
			b.WriteString(in + string(key) + ": ")
			writeValue(b, e.V, in)
			if i < len(t)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "}")
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[\n")
		for i, e := range t {
			b.WriteString(in)
			writeValue(b, e, in)
			if i < len(t)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "]")
	default:
		raw, _ := marshalNoEscape(t)
		b.Write(raw)
	}
}

func marshalNoEscape(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
