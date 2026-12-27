package op

import (
	"encoding"
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// OpenAPI describes all operations as an OpenAPI 3.1 document. In the answers a type the program
// names stands once; what goes in stands whole, as a model's tools take it (Op.In).
func (r *Registry) OpenAPI(title, version string) map[string]any {
	paths, types := map[string]any{}, r.typed()
	refused := map[string]any{"description": "It did not work: what happened, why and what helps.", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Fault"}}}}
	for _, o := range r.All() {
		about := o.About
		if o.Closed != "" {
			about += " Not for an AI: " + o.Closed
		}
		answers := map[string]any{
			"200":     map[string]any{"description": "Done.", "content": map[string]any{"application/json": map[string]any{"schema": types.of(o.Name, o.out)}}},
			"default": refused,
		}
		post := map[string]any{
			"operationId": o.Name, "summary": o.Doing().En, "description": about, "x-kind": o.Kind,
			"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": o.In}}},
			"responses":   answers,
		}
		if o.Later {
			answers["204"] = map[string]any{"description": "This key was here before, so nothing was done again."}
			post["parameters"] = []any{
				map[string]any{"in": "header", "name": "Idempotency-Key", "schema": map[string]any{"type": "string", "minLength": 16, "maxLength": 64}, "description": "Your own name for this call: sent again within 14 days, it counts once."},
				map[string]any{"in": "header", "name": "X-At", "schema": map[string]any{"type": "string", "format": "date-time"}, "description": "When the person did it, if that was earlier; at most 14 days ago."},
			}
		}
		paths["/api/"+o.Name] = map[string]any{"post": post}
	}
	str := map[string]any{"type": "string"}
	schemas := types.all()
	schemas["Fault"] = map[string]any{
		"type": "object", "required": []string{"error", "code"},
		"properties": map[string]any{"error": str, "code": str, "detail": str, "next": str, "operation": str, "raw": str},
	}
	return map[string]any{
		"openapi": "3.1.0", "info": map[string]any{"title": title, "version": version},
		"paths":      paths,
		"components": map[string]any{"schemas": schemas},
	}
}

// typed describes types for a document: each one the program names once, and a reference to it elsewhere.
type typed struct {
	refs  map[reflect.Type]*jsonschema.Schema // for schemaOf: how types look, a reference for a named one
	names map[reflect.Type]string
	// named are those nothing referred to so far, by the reference; asked those something did.
	named map[string]reflect.Type
	asked []reflect.Type
}

const schemasAt = "#/components/schemas/"

func (r *Registry) typed() *typed {
	d := &typed{refs: map[reflect.Type]*jsonschema.Schema{}, names: map[reflect.Type]string{}, named: map[string]reflect.Type{}}
	short, full := map[string]int{"Fault": 1}, map[string]int{}
	for t := range r.used {
		if r.types[t] == nil && t.Kind() == reflect.Struct && t.Name() != "" && !writesItself(t) {
			d.names[t] = ""
			short[nameOf(t)]++
			full[packageOf(t)+nameOf(t)]++
		}
	}
	maps.Copy(d.refs, r.types)
	for t := range d.names {
		name := nameOf(t)
		if short[name] > 1 {
			name = packageOf(t) + name
		}
		if full[packageOf(t)+nameOf(t)] > 1 { // of two functions of one package: stays where it is used
			delete(d.names, t)
			continue
		}
		d.names[t], d.refs[t], d.named[schemasAt+name] = name, &jsonschema.Schema{Ref: schemasAt + name}, t
	}
	return d
}

// writesItself: its fields are not what it looks like, as with a time.
func writesItself(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(reflect.TypeFor[json.Marshaler]()) || p.Implements(reflect.TypeFor[encoding.TextMarshaler]())
}

var (
	folders = regexp.MustCompile(`[\w.-]+/`)
	signs   = regexp.MustCompile(`\W+`)
)

// nameOf is the type's name; that of List[some/crm.Company] is List_crm_Company.
func nameOf(t reflect.Type) string {
	return strings.Trim(signs.ReplaceAllString(folders.ReplaceAllString(t.Name(), ""), "_"), "_")
}

func packageOf(t reflect.Type) string {
	return signs.ReplaceAllString(path.Base(t.PkgPath()), "_") + "_"
}

// bare is what t is a pointer to, or a list of.
func bare(t reflect.Type) reflect.Type {
	for t.Name() == "" && slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map}, t.Kind()) {
		t = t.Elem()
	}
	return t
}

// of is t as it stands in what is called of.
func (d *typed) of(of string, t reflect.Type) *jsonschema.Schema {
	if d.names[t] != "" {
		return d.note(d.refs[t])
	}
	return d.whole(of, t)
}

// whole describes t with its fields, and what is embedded in it, whose fields are its own.
func (d *typed) whole(of string, t reflect.Type) *jsonschema.Schema {
	refs := maps.Clone(d.refs)
	delete(refs, t)
	d.unname(t, refs)
	return d.note(schemaOf(of, t, refs))
}

// unname takes the references away of what is embedded in t.
func (d *typed) unname(t reflect.Type, refs map[reflect.Type]*jsonschema.Schema) {
	if t = bare(t); t.Kind() != reflect.Struct {
		return
	}
	for _, f := range reflect.VisibleFields(t) {
		if f.Anonymous && d.names[f.Type] != "" {
			delete(refs, f.Type)
		} else if !f.Anonymous && bare(f.Type).Name() == "" {
			d.unname(f.Type, refs)
		}
	}
}

// note keeps what s refers to, for all.
func (d *typed) note(s *jsonschema.Schema) *jsonschema.Schema {
	if s == nil {
		return nil
	}
	if t := d.named[s.Ref]; t != nil {
		d.asked = append(d.asked, t)
		delete(d.named, s.Ref)
	}
	for _, p := range s.Properties {
		d.note(p)
	}
	d.note(s.Items)
	d.note(s.AdditionalProperties)
	return s
}

// all are the types something refers to, and those they refer to.
func (d *typed) all() map[string]any {
	out := map[string]any{}
	for i := 0; i < len(d.asked); i++ {
		t := d.asked[i]
		out[d.names[t]] = d.whole(d.names[t], t)
	}
	return out
}
