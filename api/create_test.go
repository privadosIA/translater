package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/privadosIA/translater/character"
)

// diskEnv es un servidor cuyo almacén es una carpeta real.
func diskEnv(t *testing.T, opts ...func(*Config)) (*testEnv, string) {
	t.Helper()
	dir := t.TempDir()
	all := append([]func(*Config){func(c *Config) { c.Store = character.DirStore{Dir: dir} }}, opts...)
	return newTestServer(t, all...), dir
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestCreateCharacter(t *testing.T) {
	env, dir := diskEnv(t)
	body := testPack("yoda", `"direct_map": {"hola": "jarl"}`)

	rec := env.postJSON("/api/characters", body, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/characters/yoda" {
		t.Errorf("Location = %q", loc)
	}
	var d detailResponse
	decode(t, rec, &d)
	if d.ID != "yoda" || d.Blocks.DirectMap != 1 {
		t.Errorf("detalle = %+v", d)
	}

	// El archivo contiene exactamente el JSON recibido.
	got, err := os.ReadFile(filepath.Join(dir, "yoda.json"))
	if err != nil || string(got) != body {
		t.Errorf("archivo = %q, %v", got, err)
	}
	if names := filesIn(t, dir); len(names) != 1 {
		t.Errorf("la carpeta debería tener solo yoda.json: %v", names)
	}

	// Es visible de inmediato, sin reiniciar.
	if rec := env.get("/api/characters/yoda"); rec.Code != http.StatusOK {
		t.Errorf("GET detalle: código %d", rec.Code)
	}
	var list listResponse
	decode(t, env.get("/api/characters"), &list)
	found := false
	for _, c := range list.Characters {
		found = found || c.ID == "yoda"
	}
	if !found {
		t.Error("el listado no incluye yoda")
	}

	// Y se puede traducir con él enseguida.
	if rec := env.get("/api/health"); !strings.Contains(rec.Body.String(), `"characters":4`) {
		t.Errorf("salud: %s", rec.Body)
	}
}

func TestCreateInvalidPackage(t *testing.T) {
	env, dir := diskEnv(t)
	rec := env.postJSON("/api/characters", testPack("Yoda Maestro", ""), true)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d, quería 422", rec.Code)
	}
	e := errorOf(t, rec)
	if e.Code != "invalid_character" || len(e.Details) != 1 {
		t.Fatalf("error = %+v", e)
	}
	if d := e.Details[0]; d.File != "entrada" || d.Path != "meta.id" || d.Message == "" {
		t.Errorf("detalle = %+v", d)
	}
	if names := filesIn(t, dir); len(names) != 0 {
		t.Errorf("no debe guardarse nada: %v", names)
	}
	if _, ok := env.cat.Get("Yoda Maestro"); ok {
		t.Error("no debe añadirse al catálogo")
	}
}

func TestCreateReportsEveryError(t *testing.T) {
	env, _ := diskEnv(t)
	body := `{"schema_version": 1,
		"meta": {"id": "x", "name": "X", "description": "d", "default_intensity": 9},
		"regex_rules": [{"name": "rota", "pattern": "(abc", "replace": "x"}]}`
	rec := env.postJSON("/api/characters", body, true)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d", rec.Code)
	}
	e := errorOf(t, rec)
	if len(e.Details) != 2 || e.Details[0].Path != "meta.default_intensity" || e.Details[1].Path != "regex_rules[0].pattern" {
		t.Errorf("detalles = %+v", e.Details)
	}
}

func TestCreateMalformedJSON(t *testing.T) {
	env, dir := diskEnv(t)
	for _, body := range []string{`{"schema_version": 1,`, `no es json`, `{"schema_version": 1, "injector": {}}`, ``} {
		rec := env.postJSON("/api/characters", body, true)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: código %d, quería 422", body, rec.Code)
			continue
		}
		if e := errorOf(t, rec); e.Code != "invalid_character" || len(e.Details) == 0 || e.Details[0].Message == "" {
			t.Errorf("%q: error = %+v", body, e)
		}
	}
	if names := filesIn(t, dir); len(names) != 0 {
		t.Errorf("no debe guardarse nada: %v", names)
	}
}

func TestCreateIDOfSeriesCharacter(t *testing.T) {
	env, dir := diskEnv(t)
	rec := env.postJSON("/api/characters", testPack("chiquito", ""), true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("código %d, quería 409", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "id_in_use" || !strings.Contains(e.Message, "chiquito") {
		t.Errorf("error = %+v", e)
	}
	if env.cat.Len() != 3 || len(filesIn(t, dir)) != 0 {
		t.Error("no debe cambiar nada")
	}
}

func TestCreateIDOfUnloadedFile(t *testing.T) {
	env, dir := diskEnv(t)
	existing := filepath.Join(dir, "yoda.json")
	if err := os.WriteFile(existing, []byte("contenido original"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := env.postJSON("/api/characters", testPack("yoda", ""), true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("código %d, quería 409", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "id_in_use" {
		t.Errorf("código de error %q", e.Code)
	}
	if got, _ := os.ReadFile(existing); string(got) != "contenido original" {
		t.Errorf("el archivo existente cambió: %q", got)
	}
	if strings.Contains(rec.Body.String(), dir) {
		t.Errorf("la respuesta no debe mostrar rutas del disco: %s", rec.Body)
	}
}

func TestCreateSameIDSimultaneously(t *testing.T) {
	env, dir := diskEnv(t)
	body := testPack("yoda", "")
	const n = 10

	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = env.postJSON("/api/characters", body, true).Code
		}()
	}
	close(start)
	wg.Wait()

	created, conflicts := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
		default:
			t.Errorf("código inesperado %d", c)
		}
	}
	if created != 1 || conflicts != n-1 {
		t.Errorf("201: %d y 409: %d; quería 1 y %d", created, conflicts, n-1)
	}
	if names := filesIn(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("archivos = %v", names)
	}
}

func TestCreatedCharacterSurvivesRestart(t *testing.T) {
	env, dir := diskEnv(t)
	body := testPack("yoda", `"direct_map": {"hola": "jarl"}`)
	if rec := env.postJSON("/api/characters", body, true); rec.Code != http.StatusCreated {
		t.Fatalf("código %d", rec.Code)
	}

	// «Reiniciar»: un catálogo nuevo con la misma carpeta y un servidor nuevo.
	cat, err := character.Load(character.Source{Name: "serie", FS: testSeriesFS(t)}, character.Source{Name: dir, FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("Load tras reiniciar: %v", err)
	}
	restarted, err := New(Config{Catalog: cat, Store: character.DirStore{Dir: dir}, Token: testToken})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptestGet(restarted, "/api/characters/yoda")
	if rec.Code != http.StatusOK {
		t.Fatalf("tras reiniciar: código %d", rec.Code)
	}
	var d detailResponse
	decode(t, rec, &d)
	if d.ID != "yoda" || d.Blocks.DirectMap != 1 {
		t.Errorf("detalle tras reiniciar = %+v", d)
	}
}

func TestCreateUnsafeIDsWriteNothing(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "personajes")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := newTestServer(t, func(c *Config) { c.Store = character.DirStore{Dir: dir} })

	bad := []string{"../fuera", "../../fuera", "a/b", `a\\b`, ".", "..", "", "a b", "con.json", strings.Repeat("a", 65), "%00", "a\x00b", "ñandú"}
	for _, id := range bad {
		rec := env.postJSON("/api/characters", testPackRaw(id), true)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("id %q: código %d, quería 422 (%s)", id, rec.Code, rec.Body)
			continue
		}
		e := errorOf(t, rec)
		if len(e.Details) == 0 || e.Details[0].Path != "meta.id" {
			t.Errorf("id %q: detalles = %+v, quería un error en meta.id", id, e.Details)
		}
	}
	if names := filesIn(t, dir); len(names) != 0 {
		t.Errorf("no debe escribirse nada en la carpeta: %v", names)
	}
	if names := filesIn(t, parent); len(names) != 1 || names[0] != "personajes" {
		t.Errorf("no debe escribirse fuera de la carpeta: %v", names)
	}
}

func TestCreateTooLongIDMentionsTheLimit(t *testing.T) {
	env, _ := diskEnv(t)
	rec := env.postJSON("/api/characters", testPackRaw(strings.Repeat("a", 65)), true)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d", rec.Code)
	}
	e := errorOf(t, rec)
	if len(e.Details) != 1 || e.Details[0].Path != "meta.id" || !strings.Contains(e.Details[0].Message, "64") {
		t.Errorf("detalles = %+v", e.Details)
	}
	// 64 caracteres exactos sí valen.
	if rec := env.postJSON("/api/characters", testPackRaw(strings.Repeat("a", 64)), true); rec.Code != http.StatusCreated {
		t.Errorf("64 caracteres: código %d", rec.Code)
	}
}

func TestCreateCatalogFull(t *testing.T) {
	env, dir := diskEnv(t, func(c *Config) { c.MaxCharacters = 4 })
	if rec := env.postJSON("/api/characters", testPack("uno", ""), true); rec.Code != http.StatusCreated {
		t.Fatalf("el cuarto cabe: código %d", rec.Code)
	}
	rec := env.postJSON("/api/characters", testPack("dos", ""), true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("código %d, quería 409", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "catalog_full" {
		t.Errorf("código de error %q", e.Code)
	}
	if names := filesIn(t, dir); len(names) != 1 {
		t.Errorf("no debe guardarse nada con el catálogo lleno: %v", names)
	}
	// Un id repetido sigue siendo un conflicto de id, no de catálogo lleno.
	if e := errorOf(t, env.postJSON("/api/characters", testPack("uno", ""), true)); e.Code != "id_in_use" {
		t.Errorf("código de error %q, quería id_in_use", e.Code)
	}
}

func TestCreateWithoutStorage(t *testing.T) {
	env := newTestServer(t, func(c *Config) { c.Store = nil })
	rec := env.postJSON("/api/characters", testPack("yoda", ""), true)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("código %d, quería 403", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "no_storage" {
		t.Errorf("código de error %q", e.Code)
	}
	if env.cat.Len() != 3 {
		t.Error("el catálogo no debe cambiar")
	}
}

func TestCreateNeedsTokenAndJSON(t *testing.T) {
	env, dir := diskEnv(t)
	body := testPack("yoda", "")
	if rec := env.postJSON("/api/characters", body, false); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin token: código %d", rec.Code)
	}
	if rec := env.do(request{method: "POST", path: "/api/characters", body: body,
		header: map[string]string{"Authorization": "Bearer " + testToken, "Content-Type": "text/plain"}}); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: código %d", rec.Code)
	}
	if rec := env.postJSON("/api/characters", strings.Repeat("a", MaxBodyBytes+1), true); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("cuerpo grande: código %d", rec.Code)
	}
	ro, roDir := diskEnv(t, func(c *Config) { c.Token = "" })
	if rec := ro.postJSON("/api/characters", body, true); rec.Code != http.StatusForbidden || errorOf(t, rec).Code != "read_only" {
		t.Errorf("solo lectura: código %d", rec.Code)
	}
	if len(filesIn(t, dir))+len(filesIn(t, roDir)) != 0 {
		t.Error("ninguna de estas peticiones debe guardar nada")
	}
}

func TestCreateStoreFailureIsInternalAndLeaksNothing(t *testing.T) {
	env := newTestServer(t, func(c *Config) {
		c.Store = &memStore{err: errors.New("open /var/secreto/personajes/yoda.json: permission denied")}
	})
	rec := env.postJSON("/api/characters", testPack("yoda", ""), true)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("código %d, quería 500", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "internal" || strings.Contains(rec.Body.String(), "secreto") {
		t.Errorf("respuesta = %s", rec.Body)
	}
	if _, ok := env.cat.Get("yoda"); ok {
		t.Error("tras un fallo de guardado el personaje no debe estar en el catálogo")
	}
}

func TestCreateLogDoesNotContainThePackage(t *testing.T) {
	env, _ := diskEnv(t)
	env.postJSON("/api/characters", strings.Replace(testPack("yoda", ""), `"description": "d"`, `"description": "TEXTO-PRIVADO-DEL-PAQUETE"`, 1), true)
	logs := env.logs.String()
	for _, secret := range []string{"TEXTO-PRIVADO-DEL-PAQUETE", testToken} {
		if strings.Contains(logs, secret) {
			t.Errorf("el registro contiene %q:\n%s", secret, logs)
		}
	}
}
