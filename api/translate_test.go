package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	translater "github.com/privadosIA/translater"
	"github.com/privadosIA/translater/character"
)

const sampleText = "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Adiós!"

// Es la traducción dorada de translate/series_test.go (chiquito, intensidad 3,
// semilla 1): la API debe devolver exactamente lo mismo que el motor.
const goldenChiquito3 = "Pecador pecador, no puedor ir. Ese que llega ¿vienes mañanaa? Gracias, pecador, por jarl favoor. ¡Quietooor! ¡Hasta luego, Lucas! ¡Condemor!"

func embeddedEnv(t *testing.T, opts ...func(*Config)) *testEnv {
	t.Helper()
	cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
	if err != nil {
		t.Fatal(err)
	}
	return newTestServer(t, append([]func(*Config){func(c *Config) { c.Catalog = cat }}, opts...)...)
}

// translateReq construye el cuerpo de una petición de traducción.
func translateReq(t *testing.T, fields map[string]any) string {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type translateOut struct {
	Character string  `json:"character"`
	Text      string  `json:"text"`
	Intensity int     `json:"intensity"`
	Seed      *uint64 `json:"seed"`
}

func (e *testEnv) translate(t *testing.T, fields map[string]any) (*translateOut, int, string) {
	t.Helper()
	rec := e.postJSON("/api/translate", translateReq(t, fields), false)
	var out translateOut
	if rec.Code == http.StatusOK {
		decode(t, rec, &out)
	}
	return &out, rec.Code, rec.Body.String()
}

func TestTranslateMatchesTheEngine(t *testing.T) {
	env := embeddedEnv(t)
	out, code, body := env.translate(t, map[string]any{"character": "chiquito", "text": sampleText, "intensity": 3, "seed": 1})
	if code != http.StatusOK {
		t.Fatalf("código %d: %s", code, body)
	}
	if out.Text != goldenChiquito3 {
		t.Errorf("texto:\n got: %q\nwant: %q", out.Text, goldenChiquito3)
	}
	if out.Character != "chiquito" || out.Intensity != 3 || out.Seed == nil || *out.Seed != 1 {
		t.Errorf("respuesta = %+v", out)
	}
}

func TestTranslateSameSeedSameResponse(t *testing.T) {
	env := embeddedEnv(t)
	req := map[string]any{"character": "eugenio", "text": sampleText, "intensity": 5, "seed": 7}
	a := env.postJSON("/api/translate", translateReq(t, req), false).Body.String()
	b := env.postJSON("/api/translate", translateReq(t, req), false).Body.String()
	if a != b {
		t.Errorf("%s != %s", a, b)
	}
}

func TestTranslateDefaultIntensity(t *testing.T) {
	env := embeddedEnv(t)
	def, code, _ := env.translate(t, map[string]any{"character": "chiquito", "text": sampleText, "seed": 1})
	if code != http.StatusOK || def.Intensity != 3 {
		t.Fatalf("código %d, intensidad %d, quería 3 (la del personaje)", code, def.Intensity)
	}
	if def.Text != goldenChiquito3 {
		t.Errorf("con intensidad por defecto debe dar lo mismo que con 3: %q", def.Text)
	}
}

func TestTranslateWithoutSeed(t *testing.T) {
	env := embeddedEnv(t)
	rec := env.postJSON("/api/translate", translateReq(t, map[string]any{"character": "chiquito", "text": sampleText, "intensity": 5}), false)
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"seed"`) {
		t.Errorf("sin semilla la respuesta no debe incluirla: %s", rec.Body)
	}
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		out, _, _ := env.translate(t, map[string]any{"character": "chiquito", "text": sampleText, "intensity": 5})
		seen[out.Text] = true
	}
	if len(seen) < 2 {
		t.Error("sin semilla, 50 traducciones deberían dar al menos dos resultados distintos")
	}
}

func TestTranslateSeedZeroIsASeed(t *testing.T) {
	env := embeddedEnv(t)
	rec := env.postJSON("/api/translate", translateReq(t, map[string]any{"character": "chiquito", "text": "hola", "seed": 0}), false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"seed":0`) {
		t.Errorf("código %d: %s", rec.Code, rec.Body)
	}
}

func TestTranslateHugeSeed(t *testing.T) {
	env := embeddedEnv(t)
	rec := env.postJSON("/api/translate", `{"character": "chiquito", "text": "hola", "seed": 18446744073709551615}`, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "18446744073709551615") {
		t.Errorf("código %d: %s", rec.Code, rec.Body)
	}
}

func TestTranslateEmptyText(t *testing.T) {
	env := embeddedEnv(t)
	out, code, body := env.translate(t, map[string]any{"character": "chiquito", "text": "", "intensity": 5, "seed": 1})
	if code != http.StatusOK || out.Text != "" {
		t.Errorf("código %d, texto %q: %s", code, out.Text, body)
	}
}

func TestTranslateNeedsNoToken(t *testing.T) {
	for _, token := range []string{"", testToken} {
		env := embeddedEnv(t, func(c *Config) { c.Token = token })
		if _, code, _ := env.translate(t, map[string]any{"character": "chiquito", "text": "hola", "seed": 1}); code != http.StatusOK {
			t.Errorf("token %q: código %d", token, code)
		}
	}
}

func TestTranslateErrors(t *testing.T) {
	env := embeddedEnv(t)
	tests := []struct {
		name     string
		body     string
		wantCode int
		wantErr  string
		wantMsg  string
	}{
		{"personaje inexistente", `{"character": "no-existe", "text": "hola"}`, 404, "not_found", "no-existe"},
		{"intensidad 9", `{"character": "chiquito", "text": "hola", "intensity": 9}`, 400, "invalid_intensity", "1 y 5"},
		{"intensidad 0", `{"character": "chiquito", "text": "hola", "intensity": 0}`, 400, "invalid_intensity", "1 y 5"},
		{"intensidad negativa", `{"character": "chiquito", "text": "hola", "intensity": -2}`, 400, "invalid_intensity", ""},
		{"intensidad no entera", `{"character": "chiquito", "text": "hola", "intensity": 2.5}`, 400, "invalid_request", "intensity"},
		{"intensidad texto", `{"character": "chiquito", "text": "hola", "intensity": "alta"}`, 400, "invalid_request", "intensity"},
		{"falta el texto", `{"character": "chiquito"}`, 400, "invalid_request", "text"},
		{"texto nulo", `{"character": "chiquito", "text": null}`, 400, "invalid_request", "text"},
		{"falta el personaje", `{"text": "hola"}`, 400, "invalid_request", "character"},
		{"personaje vacío", `{"character": "", "text": "hola"}`, 400, "invalid_request", "character"},
		{"campo desconocido", `{"character": "chiquito", "text": "hola", "intensidad": 3}`, 400, "invalid_request", "intensidad"},
		{"semilla negativa", `{"character": "chiquito", "text": "hola", "seed": -1}`, 400, "invalid_request", "seed"},
		{"semilla decimal", `{"character": "chiquito", "text": "hola", "seed": 1.5}`, 400, "invalid_request", "seed"},
		{"semilla demasiado grande", `{"character": "chiquito", "text": "hola", "seed": 18446744073709551616}`, 400, "invalid_request", "seed"},
		{"semilla texto", `{"character": "chiquito", "text": "hola", "seed": "uno"}`, 400, "invalid_request", "seed"},
		{"texto no es texto", `{"character": "chiquito", "text": 5}`, 400, "invalid_request", "text"},
		{"JSON mal formado", `{"character": "chiquito",`, 400, "invalid_request", "mal formado"},
		{"cuerpo vacío", ``, 400, "invalid_request", "vacío"},
		{"no es un objeto", `[1, 2]`, 400, "invalid_request", "objeto"},
		{"dos objetos", `{"character": "chiquito", "text": "a"} {}`, 400, "invalid_request", "después"},
		{"caracteres reservados", `{"character": "chiquito", "text": "hola \udb80\udc05"}`, 400, "invalid_text", "reservados"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := env.postJSON("/api/translate", tt.body, false)
			if rec.Code != tt.wantCode {
				t.Fatalf("código %d, quería %d: %s", rec.Code, tt.wantCode, rec.Body)
			}
			e := errorOf(t, rec)
			if e.Code != tt.wantErr {
				t.Errorf("código de error %q, quería %q", e.Code, tt.wantErr)
			}
			if tt.wantMsg != "" && !strings.Contains(e.Message, tt.wantMsg) {
				t.Errorf("mensaje %q no contiene %q", e.Message, tt.wantMsg)
			}
		})
	}
}

func TestTranslateTextLimit(t *testing.T) {
	env := embeddedEnv(t)
	ok := strings.Repeat("a", MaxTextBytes)
	if _, code, body := env.translate(t, map[string]any{"character": "chiquito", "text": ok, "seed": 1}); code != http.StatusOK {
		t.Errorf("50 000 bytes: código %d: %.200s", code, body)
	}
	rec := env.postJSON("/api/translate", translateReq(t, map[string]any{"character": "chiquito", "text": ok + "a"}), false)
	if rec.Code != http.StatusBadRequest || errorOf(t, rec).Code != "invalid_text" {
		t.Errorf("50 001 bytes: código %d", rec.Code)
	}
}

func TestTranslateRuleDroppingTextFails(t *testing.T) {
	pack := testPack("devora", `"regex_rules": [{"name": "devora", "pattern": "^.*$", "replace": "x", "scope": "text"}]`)
	env := newTestServer(t)
	if _, err := env.cat.Create([]byte(pack), env.store, 0); err != nil {
		t.Fatal(err)
	}
	rec := env.postJSON("/api/translate", translateReq(t, map[string]any{"character": "devora", "text": "Mira https://example.org ya"}), false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("código %d, quería 422: %s", rec.Code, rec.Body)
	}
	e := errorOf(t, rec)
	if e.Code != "translation_failed" || !strings.Contains(e.Message, `"devora"`) {
		t.Errorf("error = %+v", e)
	}
}

func TestTranslateWithJustCreatedCharacter(t *testing.T) {
	env, _ := diskEnv(t)
	pack := testPack("yoda", `"direct_map": {"hola": "jarl"}`)
	if rec := env.postJSON("/api/characters", pack, true); rec.Code != http.StatusCreated {
		t.Fatalf("alta: código %d", rec.Code)
	}
	out, code, body := env.translate(t, map[string]any{"character": "yoda", "text": "hola", "intensity": 1, "seed": 1})
	if code != http.StatusOK || !strings.Contains(strings.ToLower(out.Text), "jarl") {
		t.Errorf("código %d: %s", code, body)
	}
}

func TestTranslateHTTPShape(t *testing.T) {
	env := embeddedEnv(t)
	if rec := env.get("/api/translate"); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
		t.Errorf("GET: código %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := env.do(request{method: "POST", path: "/api/translate", body: `{}`, header: map[string]string{"Content-Type": "text/plain"}}); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: código %d", rec.Code)
	}
	if rec := env.postJSON("/api/translate", strings.Repeat("a", MaxBodyBytes+1), false); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("cuerpo grande: código %d", rec.Code)
	}
}

func TestTranslateConcurrentAndCached(t *testing.T) {
	env := embeddedEnv(t)
	want := map[uint64]string{}
	for seed := uint64(0); seed < 8; seed++ {
		out, _, _ := env.translate(t, map[string]any{"character": "chiquito", "text": sampleText, "intensity": 5, "seed": seed})
		want[seed] = out.Text
	}
	var wg sync.WaitGroup
	for seed := uint64(0); seed < 8; seed++ {
		for rep := 0; rep < 10; rep++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got, code, _ := env.translate(t, map[string]any{"character": "chiquito", "text": sampleText, "intensity": 5, "seed": seed})
				if code != http.StatusOK || got.Text != want[seed] {
					t.Errorf("semilla %d: código %d, texto %q", seed, code, got.Text)
				}
			}()
		}
	}
	wg.Wait()

	n := 0
	env.translators.Range(func(_, _ any) bool { n++; return true })
	if n != 1 {
		t.Errorf("se construyó un traductor por personaje: hay %d para 1 personaje", n)
	}
}
