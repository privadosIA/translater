package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/privadosIA/translater/character"
)

func (e *testEnv) put(path, body string, headers map[string]string) *httptest.ResponseRecorder {
	h := map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + testToken}
	for k, v := range headers {
		h[k] = v
	}
	return e.do(request{method: "PUT", path: path, body: body, header: h})
}

// createYoda da de alta a yoda y devuelve la huella de su paquete.
func createYoda(t *testing.T, env *testEnv) string {
	t.Helper()
	if rec := env.postJSON("/api/characters", testPack("yoda", `"direct_map": {"hola": "jarl"}`), true); rec.Code != http.StatusCreated {
		t.Fatalf("alta: código %d: %s", rec.Code, rec.Body)
	}
	return env.get("/api/characters/yoda/package").Header().Get("ETag")
}

func TestUpdateACreatedCharacter(t *testing.T) {
	env, dir := diskEnv(t)
	createYoda(t, env)

	next := testPack("yoda", `"direct_map": {"hola": "saludos", "amigo": "padawan"}`) + "\n"
	rec := env.put("/api/characters/yoda", next, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	var d detailResponse
	decode(t, rec, &d)
	if d.ID != "yoda" || d.Blocks.DirectMap != 2 {
		t.Errorf("detalle = %+v", d)
	}
	var origin struct{ Origin string }
	decode(t, rec, &origin)
	if origin.Origin != "custom" {
		t.Errorf("origin = %q, quería custom", origin.Origin)
	}
	if got, want := rec.Header().Get("ETag"), character.ETag([]byte(next)); got != want {
		t.Errorf("ETag = %q, quería %q", got, want)
	}

	if got, _ := os.ReadFile(filepath.Join(dir, "yoda.json")); string(got) != next {
		t.Errorf("archivo = %q", got)
	}
	if pkg := env.get("/api/characters/yoda/package"); pkg.Body.String() != next {
		t.Errorf("paquete = %q", pkg.Body.String())
	}
	if names := filesIn(t, dir); len(names) != 1 {
		t.Errorf("restos en la carpeta: %v", names)
	}
}

func TestUpdateASeriesCharacterCreatesACopy(t *testing.T) {
	env, dir := diskEnv(t)
	before := env.get("/api/characters/chiquito/package").Body.String()

	next := testPack("chiquito", `"direct_map": {"hola": "zzzretocado"}`)
	rec := env.put("/api/characters/chiquito", next, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "modified" {
		t.Errorf("origin = %q, quería modified", got)
	}
	if got := originsInList(t, env)["chiquito"]; got != "modified" {
		t.Errorf("origin en el listado = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "chiquito.json")); string(got) != next {
		t.Errorf("la copia = %q", got)
	}
	if before == next {
		t.Fatal("el test necesita un contenido distinto")
	}

	// La traducción ya usa el contenido nuevo.
	if code, body := translateHola(t, env, "chiquito"); code != 200 || !strings.Contains(body, "zzzretocado") {
		t.Errorf("traducción: %d %s", code, body)
	}
}

func TestUpdateRejectsAnInvalidPackage(t *testing.T) {
	env, dir := diskEnv(t)
	createYoda(t, env)
	etag := env.get("/api/characters/yoda/package").Header().Get("ETag")
	bad := `{"schema_version": 1, "meta": {"id": "yoda", "name": "Y", "description": "d", "default_intensity": 9}}`

	rec := env.put("/api/characters/yoda", bad, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d, quería 422", rec.Code)
	}
	e := errorOf(t, rec)
	if e.Code != "invalid_character" || len(e.Details) != 1 || e.Details[0].Path != "meta.default_intensity" || e.Details[0].File != "entrada" {
		t.Errorf("error = %+v", e)
	}
	if now := env.get("/api/characters/yoda/package").Header().Get("ETag"); now != etag {
		t.Error("el personaje cambió")
	}
	if names := filesIn(t, dir); len(names) != 1 {
		t.Errorf("archivos = %v", names)
	}
	for _, body := range []string{`{"schema_version": 1,`, ``, `no es json`} {
		if rec := env.put("/api/characters/yoda", body, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: código %d, quería 422", body, rec.Code)
		}
	}
}

func TestUpdateRejectsADifferentID(t *testing.T) {
	env, dir := diskEnv(t)
	createYoda(t, env)
	etag := env.get("/api/characters/yoda/package").Header().Get("ETag")

	rec := env.put("/api/characters/yoda", testPack("vader", ""), nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d, quería 422", rec.Code)
	}
	e := errorOf(t, rec)
	if len(e.Details) != 1 || e.Details[0].Path != "meta.id" || !strings.Contains(e.Details[0].Message, "yoda") {
		t.Errorf("detalles = %+v", e.Details)
	}
	if now := env.get("/api/characters/yoda/package").Header().Get("ETag"); now != etag {
		t.Error("yoda cambió")
	}
	if names := filesIn(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("archivos = %v: no debe crearse ni cambiarse nada", names)
	}
	if rec := env.get("/api/characters/vader"); rec.Code != http.StatusNotFound {
		t.Errorf("vader no debe existir: %d", rec.Code)
	}
}

func TestUpdateUnknownCharacter(t *testing.T) {
	env, dir := diskEnv(t)
	rec := env.put("/api/characters/no-existe", testPack("no-existe", ""), nil)
	if rec.Code != http.StatusNotFound || errorOf(t, rec).Code != "not_found" {
		t.Errorf("código %d", rec.Code)
	}
	if len(filesIn(t, dir)) != 0 {
		t.Error("no debe crearse nada")
	}
}

func TestUpdateWithIfMatch(t *testing.T) {
	env, _ := diskEnv(t)
	v1 := createYoda(t, env)

	// Huella correcta.
	v2pack := testPack("yoda", `"direct_map": {"hola": "dos"}`)
	rec := env.put("/api/characters/yoda", v2pack, map[string]string{"If-Match": v1})
	if rec.Code != http.StatusOK {
		t.Fatalf("con la huella actual: código %d: %s", rec.Code, rec.Body)
	}

	// Huella obsoleta: 412 y el personaje no cambia.
	rec = env.put("/api/characters/yoda", testPack("yoda", `"direct_map": {"hola": "tres"}`), map[string]string{"If-Match": v1})
	if rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("con la huella vieja: código %d, quería 412", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "precondition_failed" {
		t.Errorf("código de error %q", e.Code)
	}
	if pkg := env.get("/api/characters/yoda/package"); pkg.Body.String() != v2pack {
		t.Errorf("el personaje cambió pese al 412: %q", pkg.Body.String())
	}

	// `*` y una lista con la huella actual.
	v2 := env.get("/api/characters/yoda/package").Header().Get("ETag")
	if rec := env.put("/api/characters/yoda", testPack("yoda", ""), map[string]string{"If-Match": "*"}); rec.Code != http.StatusOK {
		t.Errorf("con *: código %d", rec.Code)
	}
	v3 := env.get("/api/characters/yoda/package").Header().Get("ETag")
	if rec := env.put("/api/characters/yoda", testPack("yoda", `"direct_map": {"a": "b"}`), map[string]string{"If-Match": `"x", ` + v3}); rec.Code != http.StatusOK {
		t.Errorf("con una lista: código %d", rec.Code)
	}
	if v2 == v3 {
		t.Error("las huellas deberían diferir")
	}
}

func TestUpdateWithoutIfMatchTheLastWriteWins(t *testing.T) {
	env, _ := diskEnv(t)
	createYoda(t, env)
	one := testPack("yoda", `"direct_map": {"hola": "uno"}`)
	two := testPack("yoda", `"direct_map": {"hola": "dos"}`)
	if rec := env.put("/api/characters/yoda", one, nil); rec.Code != http.StatusOK {
		t.Fatalf("primera: %d", rec.Code)
	}
	if rec := env.put("/api/characters/yoda", two, nil); rec.Code != http.StatusOK {
		t.Fatalf("segunda: %d", rec.Code)
	}
	if pkg := env.get("/api/characters/yoda/package"); pkg.Body.String() != two {
		t.Errorf("paquete = %q, quería el de la segunda", pkg.Body.String())
	}
}

func TestConcurrentUpdatesWithTheSameETagOnlyOneWins(t *testing.T) {
	env, _ := diskEnv(t)
	etag := createYoda(t, env)
	const n = 10

	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			body := testPack("yoda", `"direct_map": {"hola": "v`+string(rune('a'+i))+`"}`)
			codes[i] = env.put("/api/characters/yoda", body, map[string]string{"If-Match": etag}).Code
		}()
	}
	close(start)
	wg.Wait()

	ok, stale := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusPreconditionFailed:
			stale++
		default:
			t.Errorf("código inesperado %d", c)
		}
	}
	if ok != 1 || stale != n-1 {
		t.Errorf("200: %d y 412: %d; quería 1 y %d (ningún cambio se pierde en silencio)", ok, stale, n-1)
	}
}

func TestUpdateACharacterNamedCheck(t *testing.T) {
	env, _ := diskEnv(t)
	if rec := env.postJSON("/api/characters", testPack("check", ""), true); rec.Code != http.StatusCreated {
		t.Fatalf("alta: %d", rec.Code)
	}
	next := testPack("check", `"direct_map": {"hola": "ok"}`)
	if rec := env.put("/api/characters/check", next, nil); rec.Code != http.StatusOK {
		t.Fatalf("PUT: código %d: %s", rec.Code, rec.Body)
	}
	if pkg := env.get("/api/characters/check/package"); pkg.Body.String() != next {
		t.Errorf("paquete = %q", pkg.Body.String())
	}
	// Y comprobar sigue siendo comprobar.
	if rec := env.postJSON("/api/characters/check", testPack("otro", ""), true); rec.Code != http.StatusOK {
		t.Errorf("POST check: %d", rec.Code)
	}
}

func TestUpdateNeedsPermissionToWrite(t *testing.T) {
	body := testPack("yoda", `"direct_map": {"hola": "x"}`)

	env, dir := diskEnv(t)
	original := createYoda(t, env)
	check := func(name string, rec *httptest.ResponseRecorder, code int, errCode string) {
		t.Helper()
		if rec.Code != code {
			t.Errorf("%s: código %d, quería %d", name, rec.Code, code)
			return
		}
		if errCode != "" {
			if e := errorOf(t, rec); e.Code != errCode {
				t.Errorf("%s: código de error %q, quería %q", name, e.Code, errCode)
			}
		}
	}
	check("sin token", env.do(request{method: "PUT", path: "/api/characters/yoda", body: body, header: map[string]string{"Content-Type": "application/json"}}), 401, "unauthorized")
	check("token incorrecto", env.put("/api/characters/yoda", body, map[string]string{"Authorization": "Bearer otro-token-distinto-123"}), 401, "unauthorized")
	if now := env.get("/api/characters/yoda/package").Header().Get("ETag"); now != original {
		t.Error("una petición rechazada cambió el personaje")
	}
	if names := filesIn(t, dir); len(names) != 1 {
		t.Errorf("archivos = %v", names)
	}

	ro, _ := diskEnv(t, func(c *Config) { c.Token = "" })
	check("solo lectura", ro.put("/api/characters/chiquito", body, nil), 403, "read_only")

	noStore := newTestServer(t, func(c *Config) { c.Store = nil })
	check("sin carpeta", noStore.put("/api/characters/chiquito", testPack("chiquito", ""), nil), 403, "no_storage")
}

func TestUpdateLimitsAndContentType(t *testing.T) {
	env, _ := diskEnv(t)
	createYoda(t, env)
	if rec := env.put("/api/characters/yoda", "{}", map[string]string{"Content-Type": "text/plain"}); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: código %d", rec.Code)
	}
	if rec := env.put("/api/characters/yoda", strings.Repeat("a", MaxBodyBytes+1), nil); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("cuerpo grande: código %d", rec.Code)
	}
}

func TestUpdateStoreFailureIsInternalAndLeaksNothing(t *testing.T) {
	env := newTestServer(t)
	env.store.err = nil
	failing := newTestServer(t, func(c *Config) {
		c.Store = &memStore{err: errFS}
	})
	rec := failing.put("/api/characters/chiquito", testPack("chiquito", ""), nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("código %d, quería 500", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "internal" || strings.Contains(rec.Body.String(), "secreto") {
		t.Errorf("respuesta = %s", rec.Body)
	}
	if got := originOfDetail(t, failing, "chiquito"); got != "builtin" {
		t.Errorf("tras el fallo el personaje no debe cambiar: %q", got)
	}
}

func TestUpdateLogDoesNotContainThePackage(t *testing.T) {
	env, _ := diskEnv(t)
	createYoda(t, env)
	env.logs.Reset()
	env.put("/api/characters/yoda", strings.Replace(testPack("yoda", ""), `"description": "d"`, `"description": "TEXTO-PRIVADO-EDITADO"`, 1), nil)
	logs := env.logs.String()
	for _, secret := range []string{"TEXTO-PRIVADO-EDITADO", testToken} {
		if strings.Contains(logs, secret) {
			t.Errorf("el registro contiene %q", secret)
		}
	}
	if !strings.Contains(logs, "method=PUT") || !strings.Contains(logs, "status=200") {
		t.Errorf("falta la línea de la petición:\n%s", logs)
	}
}

func TestUpdateMethodsAllowed(t *testing.T) {
	env := newTestServer(t)
	rec := env.do(request{method: "DELETE", path: "/api/characters/chiquito"})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("código %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != "GET, PUT" {
		t.Errorf("Allow = %q, quería \"GET, PUT\"", allow)
	}
}

var errFS = &fsErr{}

type fsErr struct{}

func (*fsErr) Error() string { return "open /var/secreto/personajes/chiquito.json: permission denied" }

var _ atomic.Int32
