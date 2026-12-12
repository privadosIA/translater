package character

import (
	"reflect"
	"strings"
	"testing"
)

const minimalMeta = `"meta": {"id": "x", "name": "X", "description": "d", "default_intensity": 3}`

func TestDecodeDirectMapTextOrList(t *testing.T) {
	data := `{"schema_version": 1, ` + minimalMeta + `, "direct_map": {
		"hola": "jarl",
		"amigo": ["fistro", "pecador"]
	}}`
	c, err := decode("x.json", []byte(data))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := DirectMap{
		"hola":  {"jarl"},
		"amigo": {"fistro", "pecador"},
	}
	if !reflect.DeepEqual(c.DirectMap, want) {
		t.Errorf("DirectMap = %v, quería %v", c.DirectMap, want)
	}
}

func TestDecodeDirectMapBadValue(t *testing.T) {
	data := `{"schema_version": 1, ` + minimalMeta + `, "direct_map": {"hola": 7}}`
	_, err := decode("x.json", []byte(data))
	if err == nil || !strings.Contains(err.Error(), "texto o una lista de textos") {
		t.Fatalf("error = %v, quería uno sobre texto o lista", err)
	}
}

func TestDecodeStructure(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr []string // fragmentos que debe contener el error; vacío = sin error
	}{
		{
			name: "paquete mínimo válido",
			data: `{"schema_version": 1, ` + minimalMeta + `}`,
		},
		{
			name:    "campo desconocido",
			data:    `{"schema_version": 1, ` + minimalMeta + `, "injector": {}}`,
			wantErr: []string{"x.json", `"injector"`},
		},
		{
			name:    "campo desconocido dentro de una regla",
			data:    `{"schema_version": 1, ` + minimalMeta + `, "regex_rules": [{"name": "a", "pattern": "a", "replace": "b", "prob": 1}]}`,
			wantErr: []string{"x.json", `"prob"`},
		},
		{
			name:    "campo desconocido dentro de meta",
			data:    `{"schema_version": 1, "meta": {"idd": "x"}}`,
			wantErr: []string{"x.json", `"idd"`},
		},
		{
			name:    "versión no soportada",
			data:    `{"schema_version": 2, ` + minimalMeta + `}`,
			wantErr: []string{"x.json", "schema_version 2", "no está soportada"},
		},
		{
			name:    "sin versión",
			data:    `{` + minimalMeta + `}`,
			wantErr: []string{"schema_version 0", "no está soportada"},
		},
		{
			name:    "JSON mal formado",
			data:    `{"schema_version": 1,`,
			wantErr: []string{"x.json", "mal formado"},
		},
		{
			name:    "JSON vacío",
			data:    ``,
			wantErr: []string{"x.json", "vacío"},
		},
		{
			name:    "JSON con un error de sintaxis",
			data:    `{"schema_version": 1,, }`,
			wantErr: []string{"x.json", "mal formado"},
		},
		{
			name:    "contenido después del objeto",
			data:    `{"schema_version": 1, ` + minimalMeta + `} {}`,
			wantErr: []string{"x.json", "después del objeto"},
		},
		{
			name:    "clave repetida en direct_map",
			data:    `{"schema_version": 1, ` + minimalMeta + `, "direct_map": {"hola": "a", "hola": "b"}}`,
			wantErr: []string{"direct_map", `clave duplicada "hola"`},
		},
		{
			name:    "categoría repetida en wildcards",
			data:    `{"schema_version": 1, ` + minimalMeta + `, "wildcards": {"a": ["x"], "a": ["y"]}}`,
			wantErr: []string{"wildcards", `clave duplicada "a"`},
		},
		{
			name:    "tipo incorrecto",
			data:    `{"schema_version": "uno", ` + minimalMeta + `}`,
			wantErr: []string{"x.json", "schema_version"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := decode("x.json", []byte(tt.data))
			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				if len(c.DirectMap) != 0 || len(c.Wildcards) != 0 || len(c.RegexRules) != 0 || !c.Injectors.Empty() {
					t.Errorf("los bloques ausentes deberían estar vacíos: %+v", c)
				}
				return
			}
			if err == nil {
				t.Fatal("quería un error")
			}
			for _, frag := range tt.wantErr {
				if !strings.Contains(err.Error(), frag) {
					t.Errorf("error %q no contiene %q", err, frag)
				}
			}
		})
	}
}

func TestDecodeRegexRuleDefaults(t *testing.T) {
	data := `{"schema_version": 1, ` + minimalMeta + `, "regex_rules": [
		{"name": "a", "pattern": "a", "replace": ""},
		{"name": "b", "pattern": "b", "replace": "c", "scope": "text", "probability": 0, "min_intensity": 4}
	]}`
	c, err := decode("x.json", []byte(data))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	a, b := c.RegexRules[0], c.RegexRules[1]
	if a.Scope != ScopeWord || a.Probability != 1 || a.MinIntensity != 1 || !a.replaceSet {
		t.Errorf("valores por defecto incorrectos: %+v", a)
	}
	if b.Scope != ScopeText || b.Probability != 0 || b.MinIntensity != 4 {
		t.Errorf("valores explícitos perdidos (probability 0 debe respetarse): %+v", b)
	}
}
