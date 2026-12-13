package api

import (
	"net/http"
	"strings"
	"testing"

	translater "github.com/privadosIA/translater"
	"github.com/privadosIA/translater/character"
)

type listResponse struct {
	Characters []struct {
		ID               string   `json:"id"`
		Name             string   `json:"name"`
		Description      string   `json:"description"`
		DefaultIntensity int      `json:"default_intensity"`
		Tags             []string `json:"tags"`
	} `json:"characters"`
}

func TestListCharacters(t *testing.T) {
	env := newTestServer(t)
	rec := env.get("/api/characters")
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d", rec.Code)
	}
	var got listResponse
	decode(t, rec, &got)
	var ids []string
	for _, c := range got.Characters {
		ids = append(ids, c.ID)
		if c.Name == "" || c.Description == "" || c.DefaultIntensity != 3 || c.Tags == nil {
			t.Errorf("elemento incompleto: %+v", c)
		}
	}
	if strings.Join(ids, ",") != "chiquito,eugenio,klingon" {
		t.Errorf("ids = %v", ids)
	}
	if !strings.Contains(rec.Body.String(), `"tags":[]`) || strings.Contains(rec.Body.String(), `null`) {
		t.Errorf("las listas vacías deben salir como []: %s", rec.Body.String())
	}
}

func TestListIncludesNewlyCreatedCharacter(t *testing.T) {
	env := newTestServer(t)
	if _, err := env.cat.Create([]byte(testPack("yoda", "")), env.store, 0); err != nil {
		t.Fatal(err)
	}
	var got listResponse
	decode(t, env.get("/api/characters"), &got)
	var ids []string
	for _, c := range got.Characters {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, ",") != "chiquito,eugenio,klingon,yoda" {
		t.Errorf("ids = %v", ids)
	}
}

func TestListWithEmbeddedCharacters(t *testing.T) {
	cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
	if err != nil {
		t.Fatal(err)
	}
	env := newTestServer(t, func(c *Config) { c.Catalog = cat })
	var got listResponse
	decode(t, env.get("/api/characters"), &got)
	var ids []string
	for _, c := range got.Characters {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, ",") != "caballeros-ni,chef-sueco,chiquito,eugenio,klingon,pijus-magnificus,pipeta,poncio-pilatos,yoda" {
		t.Errorf("ids = %v", ids)
	}
}

type detailResponse struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	DefaultIntensity int      `json:"default_intensity"`
	Avatar           string   `json:"avatar"`
	Tags             []string `json:"tags"`
	Sources          []string `json:"sources"`
	PreserveCase     bool     `json:"preserve_case"`
	Blocks           struct {
		DirectMap  int `json:"direct_map"`
		Wildcards  int `json:"wildcards"`
		RegexRules int `json:"regex_rules"`
		Injectors  int `json:"injectors"`
	} `json:"blocks"`
}

func TestCharacterDetailWithSources(t *testing.T) {
	cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
	if err != nil {
		t.Fatal(err)
	}
	env := newTestServer(t, func(c *Config) { c.Catalog = cat })

	rec := env.get("/api/characters/chiquito")
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d", rec.Code)
	}
	var d detailResponse
	decode(t, rec, &d)

	want, _ := cat.Get("chiquito")
	if d.ID != "chiquito" || !d.PreserveCase || d.DefaultIntensity != want.Meta.DefaultIntensity {
		t.Errorf("detalle = %+v", d)
	}
	if strings.Join(d.Sources, "|") != strings.Join(want.Meta.Sources, "|") || len(d.Sources) == 0 {
		t.Errorf("sources = %q, quería %q en el mismo orden", d.Sources, want.Meta.Sources)
	}
	b := d.Blocks
	if b.DirectMap != len(want.DirectMap) || b.Wildcards != len(want.Wildcards) || b.RegexRules != len(want.RegexRules) ||
		b.Injectors != len(want.Injectors.Prefix)+len(want.Injectors.Middle)+len(want.Injectors.Suffix) {
		t.Errorf("bloques = %+v", b)
	}
	if b.DirectMap == 0 || b.Wildcards == 0 || b.RegexRules == 0 || b.Injectors == 0 {
		t.Errorf("chiquito debería tener algo en cada bloque: %+v", b)
	}

	// Klingon conserva sus mayúsculas: preserve_case sale como falso.
	var k detailResponse
	decode(t, env.get("/api/characters/klingon"), &k)
	if k.PreserveCase {
		t.Error("klingon debería tener preserve_case falso")
	}
}

func TestCharacterDetailEmptyLists(t *testing.T) {
	env := newTestServer(t)
	rec := env.get("/api/characters/eugenio")
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`"tags":[]`, `"sources":[]`, `"avatar":""`} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %s en %s", want, body)
		}
	}
	if strings.Contains(body, "null") {
		t.Errorf("no debe haber null: %s", body)
	}
}

func TestCharacterNotFound(t *testing.T) {
	env := newTestServer(t)
	for _, id := range []string{"no-existe", "CHIQUITO", "chiquito.json", "..%2f..%2fetc", "%00"} {
		rec := env.get("/api/characters/" + id)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%q: código %d, quería 404", id, rec.Code)
			continue
		}
		if e := errorOf(t, rec); e.Code != "not_found" {
			t.Errorf("%q: código de error %q", id, e.Code)
		}
	}
	// El mensaje repite el id entre comillas y escapado: no puede alterar la forma de la respuesta.
	rec := env.get("/api/characters/" + `a%22%7D%7Dx`)
	e := errorOf(t, rec)
	if want := `personaje no encontrado: "a\"}}x"`; e.Message != want {
		t.Errorf("mensaje = %q, quería %q", e.Message, want)
	}
}

func TestHealth(t *testing.T) {
	type health struct {
		Status        string `json:"status"`
		Characters    int    `json:"characters"`
		WritesEnabled bool   `json:"writes_enabled"`
		CanCreate     bool   `json:"can_create"`
	}
	tests := []struct {
		name string
		opt  func(*Config)
		want health
	}{
		{"solo lectura", func(c *Config) { c.Token = "" }, health{"ok", 3, false, false}},
		{"solo lectura con carpeta", func(c *Config) { c.Token = "" }, health{"ok", 3, false, false}},
		{"token sin carpeta", func(c *Config) { c.Store = nil }, health{"ok", 3, true, false}},
		{"escritura completa", func(c *Config) {}, health{"ok", 3, true, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestServer(t, tt.opt)
			rec := env.get("/api/health")
			if rec.Code != http.StatusOK {
				t.Fatalf("código %d", rec.Code)
			}
			var got health
			decode(t, rec, &got)
			if got != tt.want {
				t.Errorf("salud = %+v, quería %+v", got, tt.want)
			}
		})
	}
}

func TestReadEndpointsNeedNoToken(t *testing.T) {
	for _, token := range []string{"", testToken} {
		env := newTestServer(t, func(c *Config) { c.Token = token })
		for _, path := range []string{"/api/health", "/api/characters", "/api/characters/chiquito"} {
			if rec := env.get(path); rec.Code != http.StatusOK {
				t.Errorf("token %q, %s: código %d", token, path, rec.Code)
			}
		}
	}
}

func TestCharactersMethodNotAllowed(t *testing.T) {
	env := newTestServer(t)
	rec := env.do(request{method: "DELETE", path: "/api/characters"})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("código %d, quería 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Errorf("Allow = %q", allow)
	}
	if e := errorOf(t, rec); e.Code != "method_not_allowed" {
		t.Errorf("código de error %q", e.Code)
	}
	if rec := env.do(request{method: "PATCH", path: "/api/characters/chiquito"}); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("PATCH detalle: código %d", rec.Code)
	}
}
