package api

import (
	"net/http"
	"strings"
	"testing"
)

type checkResponse struct {
	Valid  bool      `json:"valid"`
	Errors []Problem `json:"errors"`
}

func TestCheckValidPackage(t *testing.T) {
	env := newTestServer(t)
	before := env.cat.Len()

	rec := env.postJSON("/api/characters/check", testPack("yoda", `"direct_map": {"hola": "jarl"}`), true)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	var got checkResponse
	decode(t, rec, &got)
	if !got.Valid || len(got.Errors) != 0 {
		t.Errorf("respuesta = %+v", got)
	}
	if strings.Contains(rec.Body.String(), `"errors"`) {
		t.Errorf("un paquete válido no lleva lista de errores: %s", rec.Body)
	}
	if env.cat.Len() != before || env.store.saved != nil {
		t.Error("comprobar no debe modificar el catálogo ni guardar nada")
	}
}

func TestCheckReportsEveryError(t *testing.T) {
	env := newTestServer(t)
	body := `{"schema_version": 1,
		"meta": {"id": "x", "name": "X", "description": "d", "default_intensity": 9},
		"regex_rules": [{"name": "rota", "pattern": "(abc", "replace": "x"}]}`

	rec := env.postJSON("/api/characters/check", body, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d, quería 200 (un paquete inválido no es un error de la petición)", rec.Code)
	}
	var got checkResponse
	decode(t, rec, &got)
	if got.Valid || len(got.Errors) != 2 {
		t.Fatalf("respuesta = %+v", got)
	}
	wantPaths := []string{"meta.default_intensity", "regex_rules[0].pattern"}
	for i, p := range got.Errors {
		if p.File != "entrada" || p.Path != wantPaths[i] || p.Message == "" {
			t.Errorf("error %d = %+v, quería ruta %s en «entrada»", i, p, wantPaths[i])
		}
	}
}

func TestCheckDecodingErrors(t *testing.T) {
	env := newTestServer(t)
	tests := []struct {
		name     string
		body     string
		wantPath string // ruta esperada; vacío = sin ruta
		wantMsg  string
	}{
		{"JSON mal formado", `{"schema_version": 1,`, "", "mal formado"},
		{"no es JSON", `esto no es json`, "", ""},
		{"campo desconocido", `{"schema_version": 1, "injector": {}}`, "", `"injector"`},
		{"versión no soportada", `{"schema_version": 2}`, "", "schema_version 2"},
		{"tipo incorrecto", `{"schema_version": 1, "meta": {"id": "x", "name": "X", "description": "d", "default_intensity": 1, "preserve_case": "no"}}`, "", "preserve_case"},
		{"clave repetida", `{"schema_version": 1, "meta": {"id": "x", "name": "X", "description": "d", "default_intensity": 1}, "direct_map": {"hola": "a", "hola": "b"}}`, "direct_map", "duplicada"},
		{"cuerpo vacío", ``, "", "vacío"},
		{"solo espacios", "  \n ", "", "vacío"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := env.postJSON("/api/characters/check", tt.body, true)
			if rec.Code != http.StatusOK {
				t.Fatalf("código %d", rec.Code)
			}
			var got checkResponse
			decode(t, rec, &got)
			if got.Valid || len(got.Errors) == 0 {
				t.Fatalf("respuesta = %+v", got)
			}
			p := got.Errors[0]
			if p.File != "entrada" || p.Message == "" {
				t.Errorf("error = %+v", p)
			}
			if tt.wantPath != "" && p.Path != tt.wantPath {
				t.Errorf("ruta = %q, quería %q", p.Path, tt.wantPath)
			}
			if tt.wantMsg != "" && !strings.Contains(p.Path+" "+p.Message, tt.wantMsg) {
				t.Errorf("el error %+v no contiene %q", p, tt.wantMsg)
			}
			if strings.Contains(p.Message, "entrada:") {
				t.Errorf("el mensaje repite el archivo: %q", p.Message)
			}
		})
	}
}

func TestCheckDoesNotCareAboutDuplicateID(t *testing.T) {
	env := newTestServer(t)
	rec := env.postJSON("/api/characters/check", testPack("chiquito", ""), true)
	var got checkResponse
	decode(t, rec, &got)
	if rec.Code != http.StatusOK || !got.Valid {
		t.Errorf("comprobar solo evalúa el formato: %d %+v", rec.Code, got)
	}
}

func TestCheckRequiresTokenAndJSON(t *testing.T) {
	env := newTestServer(t)
	body := testPack("yoda", "")

	if rec := env.postJSON("/api/characters/check", body, false); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin token: código %d, quería 401", rec.Code)
	}
	if rec := env.do(request{method: "POST", path: "/api/characters/check", body: body,
		header: map[string]string{"Authorization": "Bearer " + testToken, "Content-Type": "text/plain"}}); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: código %d, quería 415", rec.Code)
	}
	huge := strings.Repeat("a", MaxBodyBytes+1)
	if rec := env.postJSON("/api/characters/check", huge, true); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("cuerpo grande: código %d, quería 413", rec.Code)
	}

	ro := newTestServer(t, func(c *Config) { c.Token = "" })
	rec := ro.postJSON("/api/characters/check", body, true)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("solo lectura: código %d, quería 403", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "read_only" {
		t.Errorf("código de error %q", e.Code)
	}
}

func TestCheckRouteDoesNotHideCharacterNamedCheck(t *testing.T) {
	env := newTestServer(t)
	if _, err := env.cat.Create([]byte(testPack("check", "")), env.store, 0); err != nil {
		t.Fatal(err)
	}
	rec := env.get("/api/characters/check")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET del personaje «check»: código %d", rec.Code)
	}
	var d detailResponse
	decode(t, rec, &d)
	if d.ID != "check" {
		t.Errorf("detalle = %+v", d)
	}

	// Y el POST sigue comprobando.
	if rec := env.postJSON("/api/characters/check", testPack("otro", ""), true); rec.Code != http.StatusOK {
		t.Errorf("POST: código %d", rec.Code)
	}
	// Un id que no existe sigue dando 404 en GET.
	if rec := env.get("/api/characters/chec"); rec.Code != http.StatusNotFound {
		t.Errorf("código %d", rec.Code)
	}
}

func TestCheckLeavesTheCharacterFolderAlone(t *testing.T) {
	env := newTestServer(t)
	for i := 0; i < 5; i++ {
		env.postJSON("/api/characters/check", testPack("yoda", ""), true)
	}
	if env.store.saved != nil {
		t.Errorf("el almacén no debería haberse usado: %v", env.store.saved)
	}
}
