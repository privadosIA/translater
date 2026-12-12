package api

import (
	"net/http"
	"strings"
	"testing"

	translater "github.com/privadosIA/translater"
	"github.com/privadosIA/translater/character"
)

// oddPack es un paquete con sangrías y saltos de línea propios, que debe volver tal cual.
const oddPack = "{\n\t\"schema_version\": 1,   \n  \"meta\": {\"id\": \"yoda\", \"name\": \"Yoda\", \"description\": \"d\", \"default_intensity\": 1}\n}\n\n"

func TestPackageIsTheExactJSON(t *testing.T) {
	env := newTestServer(t)
	if rec := env.postJSON("/api/characters", oddPack, true); rec.Code != http.StatusCreated {
		t.Fatalf("alta: código %d", rec.Code)
	}
	rec := env.get("/api/characters/yoda/package")
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d", rec.Code)
	}
	if rec.Body.String() != oddPack {
		t.Errorf("cuerpo = %q, quería exactamente %q", rec.Body.String(), oddPack)
	}
	if ct := rec.Header().Get("Content-Type"); ct != jsonContentType {
		t.Errorf("Content-Type = %q", ct)
	}
	if got, want := rec.Header().Get("ETag"), character.ETag([]byte(oddPack)); got != want {
		t.Errorf("ETag = %q, quería %q", got, want)
	}
}

func TestPackageOfEmbeddedCharacterIsItsFile(t *testing.T) {
	cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
	if err != nil {
		t.Fatal(err)
	}
	env := newTestServer(t, func(c *Config) { c.Catalog = cat })
	rec := env.get("/api/characters/chiquito/package")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "{\n  \"schema_version\": 1,") {
		t.Fatalf("código %d: %.80s", rec.Code, rec.Body.String())
	}
	if _, err := character.Parse("x.json", rec.Body.Bytes()); err != nil {
		t.Errorf("lo devuelto debe ser un paquete válido: %v", err)
	}
}

func TestPackageETagChangesWithTheContent(t *testing.T) {
	env := newTestServer(t)
	first := env.get("/api/characters/chiquito/package")
	etag1 := first.Header().Get("ETag")

	// Dos lecturas seguidas dan la misma huella.
	if again := env.get("/api/characters/chiquito/package").Header().Get("ETag"); again != etag1 {
		t.Errorf("la huella debe ser estable: %s y %s", etag1, again)
	}

	changed := testPack("chiquito", `"direct_map": {"hola": "otro"}`)
	if _, err := env.cat.Replace("chiquito", []byte(changed), env.store, nil); err != nil {
		t.Fatal(err)
	}
	second := env.get("/api/characters/chiquito/package")
	if second.Body.String() != changed {
		t.Errorf("el cuerpo debe ser el nuevo: %q", second.Body.String())
	}
	if etag2 := second.Header().Get("ETag"); etag2 == etag1 || etag2 != character.ETag([]byte(changed)) {
		t.Errorf("ETag = %q (antes %q)", etag2, etag1)
	}
}

func TestPackageOfUnknownCharacter(t *testing.T) {
	env := newTestServer(t)
	rec := env.get("/api/characters/no-existe/package")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("código %d, quería 404", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "not_found" {
		t.Errorf("código de error %q", e.Code)
	}
}

func TestPackageNeedsNoTokenAndOnlyAllowsGET(t *testing.T) {
	for _, token := range []string{"", testToken} {
		env := newTestServer(t, func(c *Config) { c.Token = token })
		if rec := env.get("/api/characters/chiquito/package"); rec.Code != http.StatusOK {
			t.Errorf("token %q: código %d", token, rec.Code)
		}
	}
	env := newTestServer(t)
	rec := env.do(request{method: "POST", path: "/api/characters/chiquito/package", body: "{}", header: map[string]string{"Content-Type": "application/json"}})
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
		t.Errorf("POST: código %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestPackageOfACharacterNamedCheck(t *testing.T) {
	env := newTestServer(t)
	if _, err := env.cat.Create([]byte(testPack("check", "")), env.store, 0); err != nil {
		t.Fatal(err)
	}
	if rec := env.get("/api/characters/check/package"); rec.Code != http.StatusOK {
		t.Errorf("código %d", rec.Code)
	}
}
