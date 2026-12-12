package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (e *testEnv) restore(id string, headers map[string]string) (code int, body string) {
	h := map[string]string{"Authorization": "Bearer " + testToken}
	for k, v := range headers {
		h[k] = v
	}
	rec := e.do(request{method: "DELETE", path: "/api/characters/" + id + "/override", header: h})
	return rec.Code, rec.Body.String()
}

func TestRestoreAModifiedCharacter(t *testing.T) {
	env, dir := diskEnv(t)
	env.put("/api/characters/chiquito", testPack("chiquito", `"direct_map": {"hola": "zzzcambiado"}`), nil)
	if _, err := os.Stat(filepath.Join(dir, "chiquito.json")); err != nil {
		t.Fatal(err)
	}

	if code, body := env.restore("chiquito", nil); code != http.StatusNoContent || body != "" {
		t.Fatalf("código %d, cuerpo %q", code, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "chiquito.json")); !os.IsNotExist(err) {
		t.Errorf("la copia debería haber desaparecido: %v", err)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "builtin" {
		t.Errorf("origin = %q, quería builtin", got)
	}
	if got := originsInList(t, env)["chiquito"]; got != "builtin" {
		t.Errorf("origin en el listado = %q", got)
	}
}

func TestTranslationGoesBackToTheOriginalAfterRestoring(t *testing.T) {
	env, _ := diskEnv(t)
	_, original := translateHola(t, env, "chiquito")

	env.put("/api/characters/chiquito", testPack("chiquito", `"direct_map": {"hola": "zzzcambiado"}`), nil)
	if _, changed := translateHola(t, env, "chiquito"); changed == original || !strings.Contains(changed, "zzzcambiado") {
		t.Fatalf("la traducción debería cambiar: %s", changed)
	}

	env.restore("chiquito", nil)
	if _, back := translateHola(t, env, "chiquito"); back != original {
		t.Errorf("tras restaurar: %s, quería %s", back, original)
	}
}

func TestRestoreWithoutACopy(t *testing.T) {
	env, dir := diskEnv(t)
	createYoda(t, env)
	yoda := env.get("/api/characters/yoda/package").Header().Get("ETag")

	for _, id := range []string{"chiquito", "yoda"} {
		code, body := env.restore(id, nil)
		if code != http.StatusConflict || !strings.Contains(body, `"no_override"`) {
			t.Errorf("%s: código %d: %s", id, code, body)
		}
	}
	if env.get("/api/characters/yoda/package").Header().Get("ETag") != yoda {
		t.Error("yoda cambió")
	}
	if names := filesIn(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("archivos = %v", names)
	}
}

func TestRestoreUnknownCharacter(t *testing.T) {
	env, _ := diskEnv(t)
	code, body := env.restore("no-existe", nil)
	if code != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
		t.Errorf("código %d: %s", code, body)
	}
}

func TestRestoreNeedsPermissionToWrite(t *testing.T) {
	env, dir := diskEnv(t)
	env.put("/api/characters/chiquito", testPack("chiquito", ""), nil)

	rec := env.do(request{method: "DELETE", path: "/api/characters/chiquito/override"})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("sin token: código %d", rec.Code)
	}
	if code, _ := env.restore("chiquito", map[string]string{"Authorization": "Bearer otro-token-distinto-123"}); code != http.StatusUnauthorized {
		t.Errorf("token incorrecto: código %d", code)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "modified" {
		t.Errorf("una petición rechazada cambió el personaje: %q", got)
	}
	if names := filesIn(t, dir); len(names) != 1 {
		t.Errorf("archivos = %v", names)
	}

	ro, _ := diskEnv(t, func(c *Config) { c.Token = "" })
	if code, body := ro.restore("chiquito", nil); code != http.StatusForbidden || !strings.Contains(body, `"read_only"`) {
		t.Errorf("solo lectura: %d %s", code, body)
	}
	noStore := newTestServer(t, func(c *Config) { c.Store = nil })
	if code, body := noStore.restore("chiquito", nil); code != http.StatusForbidden || !strings.Contains(body, `"no_storage"`) {
		t.Errorf("sin carpeta: %d %s", code, body)
	}
}

func TestRestoreStoreFailureKeepsTheModification(t *testing.T) {
	store := &memStore{}
	env := newTestServer(t, func(c *Config) { c.Store = store })
	env.put("/api/characters/chiquito", testPack("chiquito", `"direct_map": {"hola": "zzzcambiado"}`), nil)
	store.mu.Lock()
	store.err = errFS
	store.mu.Unlock()

	rec := env.do(request{method: "DELETE", path: "/api/characters/chiquito/override", header: map[string]string{"Authorization": "Bearer " + testToken}})
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secreto") {
		t.Fatalf("código %d: %s", rec.Code, rec.Body)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "modified" {
		t.Errorf("origin = %q, el personaje debe seguir modificado", got)
	}
}

func TestRestoreWorksIfTheFileWasDeletedByHand(t *testing.T) {
	env, dir := diskEnv(t)
	env.put("/api/characters/chiquito", testPack("chiquito", ""), nil)
	os.Remove(filepath.Join(dir, "chiquito.json"))
	if code, _ := env.restore("chiquito", nil); code != http.StatusNoContent {
		t.Errorf("código %d", code)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "builtin" {
		t.Errorf("origin = %q", got)
	}
}

func TestRestoreOnlyAllowsDELETE(t *testing.T) {
	env := newTestServer(t)
	rec := env.do(request{method: "GET", path: "/api/characters/chiquito/override"})
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "DELETE" {
		t.Errorf("código %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

// Ciclo completo: modificar, restaurar y volver a modificar.
func TestModifyRestoreModifyAgain(t *testing.T) {
	env, _ := diskEnv(t)
	for i, word := range []string{"uno", "dos"} {
		if rec := env.put("/api/characters/chiquito", testPack("chiquito", `"direct_map": {"hola": "zzz`+word+`"}`), nil); rec.Code != http.StatusOK {
			t.Fatalf("PUT %d: %d", i, rec.Code)
		}
		if _, body := translateHola(t, env, "chiquito"); !strings.Contains(body, "zzz"+word) {
			t.Errorf("%s: %s", word, body)
		}
		if code, _ := env.restore("chiquito", nil); code != http.StatusNoContent {
			t.Fatalf("restaurar %d: %d", i, code)
		}
	}
}
