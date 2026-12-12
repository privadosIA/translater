package character

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// pack construye un paquete JSON con la versión 1 y el meta indicado
// (o uno válido si meta es ""), más los bloques extra.
func pack(meta, extra string) string {
	if meta == "" {
		meta = `{"id": "x", "name": "X", "description": "d", "default_intensity": 3}`
	}
	s := `{"schema_version": 1, "meta": ` + meta
	if extra != "" {
		s += ", " + extra
	}
	return s + "}"
}

func metaWith(field, value string) string {
	fields := map[string]string{
		"id": `"x"`, "name": `"X"`, "description": `"d"`, "default_intensity": `3`,
	}
	fields[field] = value
	return `{"id": ` + fields["id"] + `, "name": ` + fields["name"] +
		`, "description": ` + fields["description"] + `, "default_intensity": ` + fields["default_intensity"] + `}`
}

// checkParse ejecuta Parse y comprueba que el error (si se espera) contiene
// todos los fragmentos de wantErr.
func checkParse(t *testing.T, data string, wantErr []string) *Character {
	t.Helper()
	c, err := Parse("x.json", []byte(data))
	if len(wantErr) == 0 {
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		return c
	}
	if err == nil {
		t.Fatal("quería un error")
	}
	if !strings.Contains(err.Error(), "x.json") {
		t.Errorf("el error no nombra el archivo: %q", err)
	}
	for _, frag := range wantErr {
		if !strings.Contains(err.Error(), frag) {
			t.Errorf("error %q no contiene %q", err, frag)
		}
	}
	return nil
}

func TestValidateMeta(t *testing.T) {
	tests := []struct {
		name    string
		meta    string
		wantErr []string
	}{
		{name: "válido", meta: metaWith("id", `"chiquito-2"`)},
		{name: "con avatar y tags", meta: `{"id": "x", "name": "X", "description": "d", "default_intensity": 1, "avatar": "a.png", "tags": ["humor"]}`},
		{name: "fuentes de procedencia", meta: `{"id": "x", "name": "X", "description": "d", "default_intensity": 1, "sources": ["https://example.org/frases", "Omniglot"]}`},
		{name: "fuente vacía", meta: `{"id": "x", "name": "X", "description": "d", "default_intensity": 1, "sources": ["ok", ""]}`, wantErr: []string{"meta.sources[1]", "vacío"}},
		{name: "id con formato incorrecto", meta: metaWith("id", `"Chiquito Calzada"`), wantErr: []string{"meta.id", "no cumple el formato", "Chiquito Calzada"}},
		{name: "id vacío", meta: metaWith("id", `""`), wantErr: []string{"meta.id"}},
		{name: "id de 64 caracteres", meta: metaWith("id", `"`+strings.Repeat("a", 64)+`"`)},
		{name: "id de 65 caracteres", meta: metaWith("id", `"`+strings.Repeat("a", 65)+`"`), wantErr: []string{"meta.id", "supera los 64 caracteres"}},
		{name: "id con guion bajo", meta: metaWith("id", `"a_b"`), wantErr: []string{"meta.id"}},
		{name: "nombre vacío", meta: metaWith("name", `"  "`), wantErr: []string{"meta.name", "vacío"}},
		{name: "descripción vacía", meta: metaWith("description", `""`), wantErr: []string{"meta.description", "vacío"}},
		{name: "intensidad fuera de rango", meta: metaWith("default_intensity", `7`), wantErr: []string{"meta.default_intensity", "entre 1 y 5"}},
		{name: "intensidad cero", meta: metaWith("default_intensity", `0`), wantErr: []string{"meta.default_intensity", "entre 1 y 5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParse(t, pack(tt.meta, ""), tt.wantErr)
		})
	}
}

func TestSourcesKeepOrder(t *testing.T) {
	meta := `{"id": "x", "name": "X", "description": "d", "default_intensity": 1, "sources": ["https://example.org/frases", "Omniglot"]}`
	c := checkParse(t, pack(meta, ""), nil)
	if want := []string{"https://example.org/frases", "Omniglot"}; !reflect.DeepEqual(c.Meta.Sources, want) {
		t.Errorf("Sources = %v, quería %v", c.Meta.Sources, want)
	}
}

func TestPreserveCase(t *testing.T) {
	tests := []struct {
		name    string
		field   string // fragmento extra de meta; vacío = ausente
		want    bool
		wantErr []string
	}{
		{name: "por defecto", want: true},
		{name: "true explícito", field: `, "preserve_case": true`, want: true},
		{name: "desactivado", field: `, "preserve_case": false`, want: false},
		{name: "tipo incorrecto", field: `, "preserve_case": "no"`, wantErr: []string{"preserve_case"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := `{"id": "x", "name": "X", "description": "d", "default_intensity": 1` + tt.field + `}`
			c := checkParse(t, pack(meta, ""), tt.wantErr)
			if c == nil {
				return
			}
			if got := c.Meta.KeepCase(); got != tt.want {
				t.Errorf("KeepCase() = %v, quería %v", got, tt.want)
			}
		})
	}
}

func TestValidateMetaMissing(t *testing.T) {
	_, err := Parse("x.json", []byte(`{"schema_version": 1}`))
	if err == nil {
		t.Fatal("un paquete sin meta debería fallar")
	}
	for _, path := range []string{"meta.id", "meta.name", "meta.description", "meta.default_intensity"} {
		if !strings.Contains(err.Error(), path) {
			t.Errorf("error sin %s: %q", path, err)
		}
	}
}

func TestValidateDirectMap(t *testing.T) {
	tests := []struct {
		name    string
		extra   string
		wantErr []string
	}{
		{name: "texto único", extra: `"direct_map": {"hola": "jarl"}`},
		{name: "expresión de varias palabras", extra: `"direct_map": {"no puedo": "no puedor"}`},
		{name: "clave duplicada por mayúsculas", extra: `"direct_map": {"Hola": "a", "hola": "b"}`, wantErr: []string{"direct_map", "duplicada", `"Hola"`, `"hola"`}},
		{name: "lista vacía", extra: `"direct_map": {"hola": []}`, wantErr: []string{`direct_map["hola"]`, "al menos una alternativa"}},
		{name: "clave vacía", extra: `"direct_map": {" ": "a"}`, wantErr: []string{"clave no puede estar vacía"}},
		{
			name:  "referencia a comodín existente",
			extra: `"direct_map": {"amigo": "{apelativo}"}, "wildcards": {"apelativo": ["fistro"]}`,
		},
		{
			name:    "referencia a comodín inexistente",
			extra:   `"direct_map": {"amigo": ["ok", "{insulto}"]}`,
			wantErr: []string{`direct_map["amigo"][1]`, `"insulto"`, "no existe"},
		},
		{name: "llaves escapadas", extra: `"direct_map": {"json": "{{insulto}}"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParse(t, pack("", tt.extra), tt.wantErr)
		})
	}
}

func TestDirectMapAlternativesCount(t *testing.T) {
	c := checkParse(t, pack("", `"direct_map": {"amigo": ["fistro", "pecador"]}`), nil)
	if got := len(c.DirectMap["amigo"]); got != 2 {
		t.Errorf("alternativas de amigo = %d, quería 2", got)
	}
}

func TestValidateWildcards(t *testing.T) {
	tests := []struct {
		name    string
		extra   string
		wantErr []string
	}{
		{name: "válido", extra: `"wildcards": {"apelativo": ["a", "b"], "otra_cosa-2": ["c"]}`},
		{name: "lista vacía", extra: `"wildcards": {"apelativo": []}`, wantErr: []string{"wildcards.apelativo", "al menos un texto"}},
		{name: "nombre con mayúsculas", extra: `"wildcards": {"Apelativo": ["a"]}`, wantErr: []string{"wildcards.Apelativo", "nombre de categoría"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParse(t, pack("", tt.extra), tt.wantErr)
		})
	}
}

func TestValidateInjectors(t *testing.T) {
	tests := []struct {
		name    string
		extra   string
		wantErr []string
	}{
		{name: "solo sufijos", extra: `"injectors": {"suffix": ["jarl"]}`},
		{name: "listas vacías", extra: `"injectors": {"prefix": [], "middle": [], "suffix": []}`},
		{
			name:    "texto vacío en prefix",
			extra:   `"injectors": {"prefix": ["bien", ""]}`,
			wantErr: []string{"injectors.prefix[1]", "vacío"},
		},
		{
			name:  "referencia a comodín existente",
			extra: `"injectors": {"middle": ["{apelativo}"]}, "wildcards": {"apelativo": ["fistro"]}`,
		},
		{
			name:    "referencia a comodín inexistente",
			extra:   `"injectors": {"suffix": ["ok", "{insulto}"]}, "wildcards": {"apelativo": ["fistro"]}`,
			wantErr: []string{"injectors.suffix[1]", `"insulto"`},
		},
		{name: "llave sin cerrar", extra: `"injectors": {"suffix": ["{abc"]}`, wantErr: []string{"injectors.suffix[0]", "sin cerrar"}},
		{name: "llave de cierre suelta", extra: `"injectors": {"suffix": ["a}"]}`, wantErr: []string{"injectors.suffix[0]", "sin pareja"}},
		{name: "categoría con mayúsculas", extra: `"injectors": {"suffix": ["{Insulto}"]}`, wantErr: []string{"injectors.suffix[0]", "{Insulto}"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := checkParse(t, pack("", tt.extra), tt.wantErr)
			if c != nil && tt.name == "solo sufijos" {
				if len(c.Injectors.Prefix) != 0 || len(c.Injectors.Middle) != 0 || len(c.Injectors.Suffix) != 1 {
					t.Errorf("injectors = %+v", c.Injectors)
				}
			}
		})
	}
}

func TestWildcardRefs(t *testing.T) {
	tests := []struct {
		name         string
		text         string
		regexReplace bool
		want         []string
		wantErr      bool
	}{
		{name: "sin referencias", text: "hola"},
		{name: "una", text: "hola {a}", want: []string{"a"}},
		{name: "varias en orden", text: "{b} y {a}-{b}", want: []string{"b", "a", "b"}},
		{name: "escape de apertura y cierre", text: "{{a}} y {b}", want: []string{"b"}},
		{name: "llave triple", text: "{{{a}}}", want: []string{"a"}},
		{name: "grupo ${nombre} en replace", text: "${nombre}-{a}", regexReplace: true, want: []string{"a"}},
		{name: "${nombre} fuera de replace es comodín", text: "${nombre}", want: []string{"nombre"}},
		{name: "dólar literal antes de comodín", text: "$${a}", regexReplace: true, want: []string{"a"}},
		{name: "$1 en replace", text: "$1{a}", regexReplace: true, want: []string{"a"}},
		{name: "${ sin cerrar", text: "${nombre", regexReplace: true, wantErr: true},
		{name: "llave vacía", text: "{}", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tpl, err := ParseTemplate(tt.text, tt.regexReplace)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tt.wantErr)
			}
			got := tpl.Categories()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("refs = %v, quería %v", got, tt.want)
			}
		})
	}
}

func TestValidateRegexRules(t *testing.T) {
	tests := []struct {
		name    string
		extra   string
		wantErr []string
	}{
		{name: "válida", extra: `"regex_rules": [{"name": "a", "pattern": "(\\w+)ar\\b", "replace": "${1}arl", "scope": "sentence", "probability": 0.5, "min_intensity": 3}]`},
		{name: "replace vacío es válido", extra: `"regex_rules": [{"name": "a", "pattern": "x", "replace": ""}]`},
		{
			name:    "patrón inválido",
			extra:   `"regex_rules": [{"name": "rota", "pattern": "(abc", "replace": "x"}]`,
			wantErr: []string{"regex_rules[0].pattern", `"rota"`, "missing closing )"},
		},
		{
			name:    "lookbehind no soportado por RE2",
			extra:   `"regex_rules": [{"name": "lb", "pattern": "(?<=a)b", "replace": "x"}]`,
			wantErr: []string{"regex_rules[0].pattern", `"lb"`},
		},
		{
			name:    "nombre duplicado",
			extra:   `"regex_rules": [{"name": "a", "pattern": "x", "replace": "y"}, {"name": "a", "pattern": "z", "replace": "y"}]`,
			wantErr: []string{"regex_rules[1].name", "duplicado", "regex_rules[0]"},
		},
		{name: "nombre vacío", extra: `"regex_rules": [{"pattern": "x", "replace": "y"}]`, wantErr: []string{"regex_rules[0].name"}},
		{name: "patrón vacío", extra: `"regex_rules": [{"name": "a", "replace": "y"}]`, wantErr: []string{"regex_rules[0].pattern", "vacío"}},
		{name: "falta replace", extra: `"regex_rules": [{"name": "a", "pattern": "x"}]`, wantErr: []string{"regex_rules[0].replace", "obligatorio"}},
		{name: "ámbito inválido", extra: `"regex_rules": [{"name": "a", "pattern": "x", "replace": "y", "scope": "line"}]`, wantErr: []string{"regex_rules[0].scope", `"line"`}},
		{name: "probabilidad fuera de rango", extra: `"regex_rules": [{"name": "a", "pattern": "x", "replace": "y", "probability": 1.5}]`, wantErr: []string{"regex_rules[0].probability", "entre 0 y 1"}},
		{name: "intensidad mínima fuera de rango", extra: `"regex_rules": [{"name": "a", "pattern": "x", "replace": "y", "min_intensity": 6}]`, wantErr: []string{"regex_rules[0].min_intensity", "entre 1 y 5"}},
		{
			name:    "comodín inexistente en replace",
			extra:   `"regex_rules": [{"name": "a", "pattern": "x", "replace": "y {insulto}"}]`,
			wantErr: []string{"regex_rules[0].replace", `"insulto"`},
		},
		{
			name:  "comodín existente en replace junto a grupo",
			extra: `"regex_rules": [{"name": "a", "pattern": "(?P<w>x)", "replace": "${w} {apelativo}"}], "wildcards": {"apelativo": ["fistro"]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParse(t, pack("", tt.extra), tt.wantErr)
		})
	}
}

func TestRegexRuleDefaultsAndCompiled(t *testing.T) {
	c := checkParse(t, pack("", `"regex_rules": [{"name": "a", "pattern": "o+", "replace": "0"}]`), nil)
	r := c.RegexRules[0]
	if r.Scope != ScopeWord || r.Probability != 1 || r.MinIntensity != 1 {
		t.Errorf("valores por defecto = %q, %v, %d; quería word, 1, 1", r.Scope, r.Probability, r.MinIntensity)
	}
	if r.Regexp == nil {
		t.Fatal("la regla debería llevar la expresión compilada")
	}
	if got := r.Regexp.ReplaceAllString("hoooola", r.Replace); got != "h0la" {
		t.Errorf("Regexp aplicada = %q, quería h0la", got)
	}
}

func TestParseAccumulatesErrors(t *testing.T) {
	data := pack(
		metaWith("default_intensity", `9`), // fallo 1
		`"direct_map": {"hola": []},`+ // fallo 2
			`"regex_rules": [{"name": "a", "pattern": "x", "replace": "y"}, {"name": "b", "pattern": "(", "replace": "y"}]`, // fallo 3
	)
	_, err := Parse("personaje.json", []byte(data))
	if err == nil {
		t.Fatal("quería un error")
	}

	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) {
		t.Fatalf("el error no agrupa varios: %T", err)
	}
	errs := joined.Unwrap()
	if len(errs) != 3 {
		t.Fatalf("hay %d errores, quería 3: %v", len(errs), err)
	}

	wantPaths := []string{"meta.default_intensity", `direct_map["hola"]`, "regex_rules[1].pattern"}
	for i, e := range errs {
		var fe *FieldError
		if !errors.As(e, &fe) {
			t.Fatalf("error %d no es *FieldError: %T", i, e)
		}
		if fe.File != "personaje.json" || fe.Path != wantPaths[i] {
			t.Errorf("error %d = {%s %s}, quería {personaje.json %s}", i, fe.File, fe.Path, wantPaths[i])
		}
	}
}
