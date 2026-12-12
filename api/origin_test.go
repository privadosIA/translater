package api

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func originsInList(t *testing.T, env *testEnv) map[string]string {
	t.Helper()
	var got struct {
		Characters []struct {
			ID     string `json:"id"`
			Origin string `json:"origin"`
		} `json:"characters"`
	}
	decode(t, env.get("/api/characters"), &got)
	out := map[string]string{}
	for _, c := range got.Characters {
		out[c.ID] = c.Origin
	}
	return out
}

func originOfDetail(t *testing.T, env *testEnv, id string) string {
	t.Helper()
	var d struct {
		Origin string `json:"origin"`
	}
	rec := env.get("/api/characters/" + id)
	if rec.Code != http.StatusOK {
		t.Fatalf("detalle de %s: código %d", id, rec.Code)
	}
	decode(t, rec, &d)
	return d.Origin
}

func TestOriginOfSeriesCharacters(t *testing.T) {
	env := newTestServer(t)
	for id, origin := range originsInList(t, env) {
		if origin != "builtin" {
			t.Errorf("listado: %s = %q, quería builtin", id, origin)
		}
		if got := originOfDetail(t, env, id); got != "builtin" {
			t.Errorf("detalle: %s = %q, quería builtin", id, got)
		}
	}
}

func TestOriginOfACreatedCharacter(t *testing.T) {
	env := newTestServer(t)
	rec := env.postJSON("/api/characters", testPack("yoda", ""), true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alta: código %d", rec.Code)
	}
	var created struct {
		Origin string `json:"origin"`
	}
	decode(t, rec, &created)
	if created.Origin != "custom" {
		t.Errorf("la respuesta del alta lleva origin %q, quería custom", created.Origin)
	}
	if got := originsInList(t, env)["yoda"]; got != "custom" {
		t.Errorf("listado: yoda = %q", got)
	}
	if got := originOfDetail(t, env, "yoda"); got != "custom" {
		t.Errorf("detalle: yoda = %q", got)
	}
}

func TestOriginOfAModifiedCharacter(t *testing.T) {
	env := newTestServer(t)
	if _, err := env.cat.Replace("chiquito", []byte(testPack("chiquito", "")), env.store, nil); err != nil {
		t.Fatal(err)
	}
	origins := originsInList(t, env)
	if origins["chiquito"] != "modified" || origins["eugenio"] != "builtin" || origins["klingon"] != "builtin" {
		t.Errorf("listado = %v", origins)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "modified" {
		t.Errorf("detalle = %q", got)
	}

	if _, err := env.cat.Restore("chiquito", env.store); err != nil {
		t.Fatal(err)
	}
	if got := originOfDetail(t, env, "chiquito"); got != "builtin" {
		t.Errorf("tras restaurar: %q", got)
	}
}

// --- la traducción sigue al catálogo ------------------------------------------------

func translateHola(t *testing.T, env *testEnv, id string) (int, string) {
	t.Helper()
	rec := env.postJSON("/api/translate", `{"character": "`+id+`", "text": "hola", "intensity": 1, "seed": 1}`, false)
	return rec.Code, rec.Body.String()
}

func TestTranslationUsesTheNewContentAfterAModification(t *testing.T) {
	env := newTestServer(t) // testCatalog: «hola» -> «jarl»
	if code, body := translateHola(t, env, "chiquito"); code != 200 || !strings.Contains(body, "jarl") {
		t.Fatalf("antes: %d %s", code, body)
	}

	changed := testPack("chiquito", `"direct_map": {"hola": "zzznuevo"}`)
	if _, err := env.cat.Replace("chiquito", []byte(changed), env.store, nil); err != nil {
		t.Fatal(err)
	}
	if code, body := translateHola(t, env, "chiquito"); code != 200 || !strings.Contains(body, "zzznuevo") || strings.Contains(body, "jarl") {
		t.Errorf("tras modificar: %d %s", code, body)
	}

	if _, err := env.cat.Restore("chiquito", env.store); err != nil {
		t.Fatal(err)
	}
	if code, body := translateHola(t, env, "chiquito"); code != 200 || !strings.Contains(body, "jarl") || strings.Contains(body, "zzznuevo") {
		t.Errorf("tras restaurar: %d %s", code, body)
	}
}

func TestTranslatorIsReusedWhileTheCharacterDoesNotChange(t *testing.T) {
	env := newTestServer(t)
	c, _ := env.cat.Get("chiquito")
	a, err := env.translatorFor(c)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := env.translatorFor(c)
	if a != b {
		t.Error("el mismo personaje debe reutilizar el traductor")
	}

	env.cat.Replace("chiquito", []byte(testPack("chiquito", "")), env.store, nil)
	c2, _ := env.cat.Get("chiquito")
	if c2 == c {
		t.Fatal("la sustitución debe ser un objeto nuevo")
	}
	d, _ := env.translatorFor(c2)
	if d == a {
		t.Error("un personaje nuevo no puede reutilizar el traductor del anterior")
	}
	n := 0
	env.translators.Range(func(_, _ any) bool { n++; return true })
	if n != 1 {
		t.Errorf("la caché debe tener una entrada por personaje, hay %d", n)
	}
}

func TestTranslationsAreConsistentWhileTheCharacterChanges(t *testing.T) {
	env := newTestServer(t)
	versions := []string{
		testPack("chiquito", `"direct_map": {"hola": "zzza"}`),
		testPack("chiquito", `"direct_map": {"hola": "zzzb"}`),
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var bad atomic.Int32
	for r := 0; r < 6; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				code, body := translateHola(t, env, "chiquito")
				// Cada respuesta es de una versión completa: nunca de una mezcla ni un error.
				if code != 200 || !(strings.Contains(body, "jarl") || strings.Contains(body, "zzza") || strings.Contains(body, "zzzb")) {
					bad.Add(1)
				}
			}
		}()
	}
	for i := 0; i < 60; i++ {
		env.cat.Replace("chiquito", []byte(versions[i%2]), env.store, nil)
		if i%10 == 9 {
			env.cat.Restore("chiquito", env.store)
		}
	}
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Errorf("%d traducciones fallaron o mezclaron versiones", bad.Load())
	}

	// Al terminar, la traducción refleja el estado final del catálogo, no uno viejo.
	final, _ := env.cat.Info("chiquito")
	code, body := translateHola(t, env, "chiquito")
	want := "jarl"
	if final.Origin == "modified" {
		want = "zzza"
		if strings.Contains(string(final.Raw), "zzzb") {
			want = "zzzb"
		}
	}
	if code != 200 || !strings.Contains(body, want) {
		t.Errorf("tras las ediciones: %d %s, quería %q", code, body, want)
	}
}
