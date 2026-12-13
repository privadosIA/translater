package translate_test

import (
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	translater "github.com/privadosIA/translater"
	"github.com/privadosIA/translater/character"
	"github.com/privadosIA/translater/translate"
)

var (
	seriesOnce sync.Once
	series     map[string]*translate.Translator
	seriesErr  error
)

// seriesTranslator devuelve el traductor de un paquete de serie.
func seriesTranslator(tb testing.TB, id string) *translate.Translator {
	tb.Helper()
	seriesOnce.Do(func() {
		cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
		if err != nil {
			seriesErr = err
			return
		}
		series = make(map[string]*translate.Translator)
		for _, c := range cat.List() {
			tr, err := translate.New(c)
			if err != nil {
				seriesErr = err
				return
			}
			series[c.Meta.ID] = tr
		}
	})
	if seriesErr != nil {
		tb.Fatalf("paquetes de serie: %v", seriesErr)
	}
	tr, ok := series[id]
	if !ok {
		tb.Fatalf("no hay paquete de serie %q", id)
	}
	return tr
}

func u64(n uint64) *uint64 { return &n }

// seriesIDs son todos los paquetes de serie.
var seriesIDs = []string{"caballeros-ni", "chef-sueco", "chiquito", "eugenio", "klingon", "pijus-magnificus", "pipeta", "poncio-pilatos", "yoda"}

const sampleText = "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Adiós!"

// Casos dorados: traducción de sampleText con la semilla 1. Si cambia el orden
// de los sorteos o un paquete, estos resultados cambian: revísalos antes de
// actualizarlos.
var golden = []struct {
	id        string
	intensity int
	want      string
}{
	{"chiquito", 1, "Pecador pecador, no puedor ir. ¿Vienes mañana? Gracias, por favor. ¡Hasta luego, Lucas, pecador!"},
	{"chiquito", 3, "Pecador pecador, no puedor ir. Ese que llega ¿vienes mañanaa? Gracias, pecador, por jarl favoor. ¡Quietooor! ¡Hasta luego, Lucas! ¡Condemor!"},
	{"chiquito", 5, "Pecador pecador, no puedor de la pradera ir. ¡Quietooor! ¿Vienes de la pradera mañanaa, jarl? ¡Condemor! Gracias, pecador, por pecador de la pradera favoor. Ese pedazo de pecador ¡hasta luego, Lucas!"},
	{"eugenio", 1, "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Adiós, yo solo me río cuando cobro!"},
	{"eugenio", 3, "Hola amigo... no puedo ir. La mare de déu, ¿vienes carai mañana, nen? Gracias, por la mare de déu favor. ¡Adiós!"},
	{"eugenio", 5, "Saben aquel que diu... Hola amigo... La mare de déu, no la mare de déu puedo coi ir, yo solo me río cuando cobro. Coi, ¿vienes mañana, nen? Carai, gracias, por carai favor, hosti tu. ¡Adiós, yo solo me río cuando cobro!"},
	{"klingon", 1, "nuqneH jup, ghobe' puedo ir. ¿Vienes mañana? Gracias. ¡Adiós, majQa'!"},
	{"klingon", 3, "HoD, nuqneH jup, ghobe' puedo ir. ¿Vienes mañana? HoD, Gracias. ¡Adiós! jup, Heghlu'meH QaQ jajvam, majQa'!"},
	{"yoda", 1, "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Adiós! Hmm, hmm."},
	{"yoda", 3, "Hola amigo, no puedo ir. Hmm, hmm. ¿Vienes mañana? Hmm, hmm. Gracias, por favor. Hmm. ¡Adiós!"},
	{"yoda", 5, "Hola amigo, no puedo ir. Hmm, hmm. ¿Vienes mañana? Hmm, hmm. Gracias, por favor. Hmm. ¡Adiós!"},
	{"klingon", 5, "nuqneH. nuqneH jup, ghobe' puedo ir. ¿Vienes SuvwI' mañana, Qu'vatlh, majQa'? Gracias. Qapla'! SuvwI', ¡Adiós! Heghlu'meH HoD QaQ nuch jajvam!"},
	{"caballeros-ni", 1, "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Adiós! ¡Ekke Ekke Ekke Ekke Ptang Zoo Boing!"},
	{"caballeros-ni", 3, "¡Ni, ni, ni! Hola amigo, no ¡Peng! puedo ir. ¿Vienes mañana? ¡Ni, ni, ni! Gracias, por ¡Ni! favor. ¡Adiós!"},
	{"caballeros-ni", 5, "¡Ni, ni, ni! Hola amigo, no ¡Peng! puedo ir. ¿Vienes ¡Ni! mañana? ¡Ni, ni, ni! ¡NI! Gracias, por ¡Peng! favor. ¡Ni, ni, ni! ¡Adiós!"},
	{"chef-sueco", 1, "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Adiós! Börk, börk, börk!"},
	{"chef-sueco", 3, "Höla amigö, nö puedo ir. ¿Vienes mañana? Gracias, pör favör. Börk, börk, börk! ¡Adiós!"},
	{"chef-sueco", 5, "Höla amigö, nö puedo ir. ¿Vienes börk mañana? Börk, börk, börk! Gracias, pör börk favör. Börk, börk, börk! ¡Adiós! Börk, börk, börk!"},
	{"pipeta", 1, "Hola amigo, no puedo ir. ¿Vienes mañana? Gracias, por favor. ¡Bye-bye! Mee-mee-mee-mee."},
	{"pipeta", 3, "¡Mee mee! Hola amigo, no mee puedo ir. Mee-mee-mee-mee. ¿Vienes mañana? Gracias, por favor. Mee-mee-mee-mee. ¡Bye-bye! ¡Mee-mee-mee!"},
	{"pipeta", 5, "¡Mee-mee-mee! meep mee-mee-mee-mee, mee-mee-mee-mee-mee-mee mee meep mee. ¡Mee mee! ¡Meep! ¿meep mee mee? Mee-mee-mee-mee. ¡Mee mee! mee-mee, mee-mee-mee mee-mee. Mee-mee-mee-mee. ¡Mee-mee-mee! ¡Bye-bye! ¡Mee mee!"},
	{"pijus-magnificus", 1, "Hola amigo, no puedo ir. ¿Vieneth mañana? Gracias, por favor. ¡Adióth!"},
	{"pijus-magnificus", 3, "Hola amigo, no puedo ir. ¿Vieneth mañana? Graciath, por favor. ¡Adióth!"},
	{"poncio-pilatos", 1, "Hola amigo, no puedo iw. ¿Vienes mañana? Gwacias, pow favor. ¡Adiós!"},
	{"poncio-pilatos", 3, "Hola amigo, no puedo iw. ¿Vienes mañana? Gwacias, pow favow. ¡Adiós!"},
}

func TestGoldenSeriesPackages(t *testing.T) {
	for _, g := range golden {
		t.Run(g.id, func(t *testing.T) {
			tr := seriesTranslator(t, g.id)
			got, err := tr.Translate(sampleText, translate.Options{Intensity: g.intensity, Seed: u64(1)})
			if err != nil {
				t.Fatalf("intensidad %d: %v", g.intensity, err)
			}
			if got != g.want {
				t.Errorf("intensidad %d:\n got: %q\nwant: %q", g.intensity, got, g.want)
			}
		})
	}
}

func TestSeriesPackagesTranslateAtEveryIntensity(t *testing.T) {
	texts := []string{
		sampleText,
		"",
		"Hola",
		"Mira https://example.org/hola y escribe a ana@example.org, son 100 euros.",
		"Primera línea.\nSegunda línea\r\nTercera.",
		"¡¡¡NO PUEDO!!! ¿Cómo? ...vale… Sr. López dijo \"adiós.\"",
		"   ",
		"ñandú, árbol, über",
	}
	for _, id := range seriesIDs {
		tr := seriesTranslator(t, id)
		for level := 1; level <= 5; level++ {
			for _, text := range texts {
				for s := uint64(0); s < 20; s++ {
					got, err := tr.Translate(text, translate.Options{Intensity: level, Seed: u64(s)})
					if err != nil {
						t.Fatalf("%s/%d semilla %d con %q: %v", id, level, s, text, err)
					}
					if !utf8.ValidString(got) {
						t.Fatalf("%s/%d: salida no válida UTF-8 para %q: %q", id, level, text, got)
					}
				}
			}
		}
	}
}

func TestKlingonKeepsItsCapitalization(t *testing.T) {
	tr := seriesTranslator(t, "klingon")
	for level := 1; level <= 5; level++ {
		for s := uint64(0); s < 100; s++ {
			for _, in := range []string{"Sí, hola amigo", "SÍ, HOLA AMIGO", "sí, hola amigo"} {
				got, err := tr.Translate(in, translate.Options{Intensity: level, Seed: u64(s)})
				if err != nil {
					t.Fatal(err)
				}
				for _, word := range []string{"HIja'", "nuqneH", "jup"} {
					if !strings.Contains(got, word) {
						t.Fatalf("nivel %d, semilla %d, %q: falta %q exacta en %q", level, s, in, word, got)
					}
				}
			}
		}
	}
}

func TestChiquitoAdaptsCapitalization(t *testing.T) {
	tr := seriesTranslator(t, "chiquito")
	// A intensidad 1 no hay reglas y casi nunca hay inyectores: se mira el reemplazo léxico.
	for s := uint64(0); s < 50; s++ {
		got, err := tr.Translate("ADIÓS", translate.Options{Intensity: 1, Seed: u64(s)})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "HASTA LUEGO, LUCAS") {
			t.Fatalf("semilla %d: %q no está en mayúsculas", s, got)
		}
	}
}

func TestConcurrentTranslationsAreRaceFree(t *testing.T) {
	tr := seriesTranslator(t, "chiquito")
	want := make([]string, 8)
	for i := range want {
		want[i], _ = tr.Translate(sampleText, translate.Options{Intensity: 5, Seed: u64(uint64(i))})
	}
	var wg sync.WaitGroup
	for i := range want {
		for rep := 0; rep < 10; rep++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got, err := tr.Translate(sampleText, translate.Options{Intensity: 5, Seed: u64(uint64(i))})
				if err != nil || got != want[i] {
					t.Errorf("semilla %d: %q, %v; quería %q", i, got, err, want[i])
				}
			}()
		}
	}
	wg.Wait()
}

func TestDifferentSeedsGiveDifferentResults(t *testing.T) {
	tr := seriesTranslator(t, "chiquito")
	seen := map[string]bool{}
	for s := uint64(0); s < 50; s++ {
		got, _ := tr.Translate(sampleText, translate.Options{Intensity: 5, Seed: u64(s)})
		seen[got] = true
	}
	if len(seen) < 2 {
		t.Error("50 semillas distintas deberían dar al menos dos resultados distintos")
	}

	seen = map[string]bool{}
	for i := 0; i < 50; i++ {
		got, _ := tr.Translate(sampleText, translate.Options{Intensity: 5})
		seen[got] = true
	}
	if len(seen) < 2 {
		t.Error("50 traducciones sin semilla deberían dar al menos dos resultados distintos")
	}
}

func FuzzTranslate(f *testing.F) {
	for _, s := range []string{
		sampleText, "", " ", "\n", "¿?", "...", "a.b", "https://x.org.", "a@b.es", "123,45",
		"Hola. Adiós.", "no puedo", "ñ\u0301", "\U000F0001", "{a}", "$1", "x\r\ny",
	} {
		f.Add(s, 3, uint64(1))
	}
	f.Fuzz(func(t *testing.T, text string, intensity int, s uint64) {
		for _, id := range seriesIDs {
			tr := seriesTranslator(t, id)
			opts := translate.Options{Intensity: intensity%7 - 1, Seed: &s}
			got, err := tr.Translate(text, opts)
			if err != nil {
				return // intensidad inválida o texto con marcadores: error esperado
			}
			if !utf8.ValidString(text) {
				continue
			}
			for _, c := range got {
				if c >= 0xF0000 && c <= 0xFFFFD {
					t.Fatalf("%s: un marcador interno se ha filtrado a la salida %q", id, got)
				}
			}
			again, err := tr.Translate(text, opts)
			if err != nil || again != got {
				t.Fatalf("%s: la misma semilla dio %q y luego %q (%v)", id, got, again, err)
			}
		}
	})
}

func TestYodaPutsTheComplementBeforeTheVerb(t *testing.T) {
	tr := seriesTranslator(t, "yoda")
	// Con intensidad 2 las reglas de orden se aplican siempre y los inyectores solo
	// añaden un «Hmm» al final: se mira el principio de la frase.
	tests := []struct{ in, want string }{
		{"Tú eres fuerte.", "Hmm, fuerte eres."},
		{"Eres fuerte.", "Hmm, fuerte eres."},
		{"ERES FUERTE.", "Hmm, FUERTE eres."},
		{"Quiero un café.", "Hmm, un café quiero."},
		{"Yo voy al mercado.", "Hmm, al mercado voy."},
		{"Es poderosa la Fuerza.", "Hmm, poderosa la Fuerza es."},
		{"Tengo miedo!", "Hmm, miedo tengo!"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			for s := uint64(0); s < 30; s++ {
				got, err := tr.Translate(tt.in, translate.Options{Intensity: 2, Seed: u64(s)})
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(got, tt.want) {
					t.Fatalf("semilla %d: %q → %q, quería que empezara por %q", s, tt.in, got, tt.want)
				}
			}
		})
	}
}

func TestYodaLeavesWhatItCannotReorderAlone(t *testing.T) {
	tr := seriesTranslator(t, "yoda")
	// Frases con comas, preguntas, conjunciones o sujetos largos: no se tocan (solo puede
	// añadirse el «Hmm» final de los inyectores).
	for _, in := range []string{
		"Tengo mucho trabajo y estoy cansado.",
		"Vas a la escuela y trabajas.",
		"Eres muy sabio, joven amigo.",
		"¿Eres fuerte?",
		"La casa es grande.",
		"No puedo ir hoy.",
		"Hola",
	} {
		for s := uint64(0); s < 30; s++ {
			got, err := tr.Translate(in, translate.Options{Intensity: 3, Seed: u64(s)})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(got, in) {
				t.Fatalf("semilla %d: %q se ha reordenado: %q", s, in, got)
			}
		}
	}
}

func TestYodaAtIntensityOneOnlyAddsHmm(t *testing.T) {
	tr := seriesTranslator(t, "yoda")
	for s := uint64(0); s < 50; s++ {
		got, err := tr.Translate("Tú eres fuerte.", translate.Options{Intensity: 1, Seed: u64(s)})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got, "Tú eres fuerte.") {
			t.Fatalf("a intensidad 1 no se reordena: %q", got)
		}
	}
}

func TestPoncioPilatosPronouncesRAsW(t *testing.T) {
	tr := seriesTranslator(t, "poncio-pilatos")
	// A partir de la intensidad 3 la sustitución es total, en español y en inglés.
	tests := []struct{ in, want string }{
		{"Please release Brian.", "Please welease Bwian."},
		{"Roma es grande.", "Woma es gwande."},
		{"ROMA, PERRO.", "WOMA, PEWO."},
		{"Poncio Pilatos", "Poncio Pilatos"},
	}
	for _, tt := range tests {
		for _, level := range []int{3, 5} {
			for s := uint64(0); s < 20; s++ {
				got, err := tr.Translate(tt.in, translate.Options{Intensity: level, Seed: u64(s)})
				if err != nil {
					t.Fatal(err)
				}
				if got != tt.want {
					t.Fatalf("nivel %d, semilla %d: %q → %q, quería %q", level, s, tt.in, got, tt.want)
				}
			}
		}
	}
}

func TestPijusMagnificusLisps(t *testing.T) {
	tr := seriesTranslator(t, "pijus-magnificus")
	tests := []struct{ in, want string }{
		{"Yes, Susan said so.", "Yeth, Thuthan thaid tho."},
		{"Sí, Susana lo dijo.", "Thí, Thuthana lo dijo."},
		{"SÍ, SUSANA.", "THÍ, THUTHANA."},
		{"Hola", "Hola"},
	}
	for _, tt := range tests {
		for s := uint64(0); s < 20; s++ {
			got, err := tr.Translate(tt.in, translate.Options{Intensity: 3, Seed: u64(s)})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("semilla %d: %q → %q, quería %q", s, tt.in, got, tt.want)
			}
		}
	}
}

func TestPipetaOnlySqueaksAtFullIntensity(t *testing.T) {
	tr := seriesTranslator(t, "pipeta")
	squeak := regexp.MustCompile(`(?i)^((mee|meep)(-(mee|meep))*|bye-bye)$`)
	words := regexp.MustCompile(`[\pL-]+`)
	for _, in := range []string{
		"Hola amigo, no puedo ir. Gracias. Adiós!",
		"Hello friend, I cannot go. Thank you. Goodbye!",
	} {
		for s := uint64(0); s < 50; s++ {
			got, err := tr.Translate(in, translate.Options{Intensity: 5, Seed: u64(s)})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range words.FindAllString(got, -1) {
				if !squeak.MatchString(w) {
					t.Fatalf("semilla %d: %q → %q contiene %q, que no es un chillido", s, in, got, w)
				}
			}
		}
	}
}

func TestPipetaSaysByeByeForGoodbye(t *testing.T) {
	tr := seriesTranslator(t, "pipeta")
	for _, in := range []string{"Adiós", "Goodbye"} {
		got, err := tr.Translate(in, translate.Options{Intensity: 1, Seed: u64(1)})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "ye-bye") {
			t.Errorf("%q → %q, quería «Bye-bye»", in, got)
		}
	}
}

func TestChefSuecoAddsDiaeresisOnlyToO(t *testing.T) {
	tr := seriesTranslator(t, "chef-sueco")
	// Sin «o» ni inyectores intermedios (solo hay prefijo/sufijo a intensidad 2), el
	// texto original queda intacto al principio.
	for s := uint64(0); s < 50; s++ {
		got, err := tr.Translate("Casa linda.", translate.Options{Intensity: 2, Seed: u64(s)})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got, "Casa linda.") {
			t.Fatalf("semilla %d: %q cambió sin tener «o»", s, got)
		}
	}
	// Con «o» aparece la diéresis, tanto en español como en inglés.
	for _, in := range []string{"Hola amigo", "Hello friend"} {
		found := false
		for s := uint64(0); s < 50 && !found; s++ {
			got, err := tr.Translate(in, translate.Options{Intensity: 5, Seed: u64(s)})
			if err != nil {
				t.Fatal(err)
			}
			found = strings.Contains(got, "ö")
		}
		if !found {
			t.Errorf("%q: ninguna de 50 semillas produjo «ö»", in)
		}
	}
}

func TestCaballerosNiAskForAShrubberyWithTheRightGender(t *testing.T) {
	tr := seriesTranslator(t, "caballeros-ni")
	tests := []struct{ in, want string }{
		{"Quiero un arbusto.", "Quiero una almáciga."},
		{"Los arbustos y otro arbusto.", "Las almácigas y otra almáciga."},
		{"Un Arbusto.", "Una almáciga."},
		{"We need a bush and a shrub.", "We need a shrubbery and a shrubbery."},
	}
	for _, tt := range tests {
		// A intensidad 1 solo puede haber un inyector en todo el texto (al principio o al
		// final): se comprueba que lo esencial del texto esté en la salida.
		for s := uint64(0); s < 30; s++ {
			got, err := tr.Translate(tt.in, translate.Options{Intensity: 1, Seed: u64(s)})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, strings.TrimSuffix(tt.want, ".")) {
				t.Fatalf("semilla %d: %q → %q, quería que contuviera %q", s, tt.in, got, tt.want)
			}
		}
	}
}

func TestCaballerosNiShoutNiAtEveryIntensity(t *testing.T) {
	tr := seriesTranslator(t, "caballeros-ni")
	for level := 1; level <= 5; level++ {
		found := false
		for s := uint64(0); s < 50 && !found; s++ {
			got, err := tr.Translate("Hola amigo. ¿Vienes mañana? Gracias.", translate.Options{Intensity: level, Seed: u64(s)})
			if err != nil {
				t.Fatal(err)
			}
			found = strings.Contains(strings.ToLower(got), "ni")
		}
		if !found {
			t.Errorf("intensidad %d: ninguna de 50 semillas produjo un «Ni»", level)
		}
	}
}

func TestKlingonUnderstandsEnglish(t *testing.T) {
	tr := seriesTranslator(t, "klingon")
	// Las mayúsculas del inglés no cambian el resultado: el klingon conserva las suyas.
	for level := 1; level <= 5; level++ {
		for s := uint64(0); s < 50; s++ {
			for _, in := range []string{"Hello friend, good warrior!", "HELLO FRIEND, GOOD WARRIOR!", "hello friend, good warrior!"} {
				got, err := tr.Translate(in, translate.Options{Intensity: level, Seed: u64(s)})
				if err != nil {
					t.Fatal(err)
				}
				for _, word := range []string{"nuqneH", "jup", "QaQ", "SuvwI'"} {
					if !strings.Contains(got, word) {
						t.Fatalf("nivel %d, semilla %d, %q: falta %q exacta en %q", level, s, in, word, got)
					}
				}
			}
		}
	}
}

func TestKlingonDropsPleaseInEnglish(t *testing.T) {
	tr := seriesTranslator(t, "klingon")
	for _, in := range []string{"Please, bring the ship.", "Bring the ship, please.", "Bring the ship, please, today."} {
		got, err := tr.Translate(in, translate.Options{Intensity: 1, Seed: u64(1)})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(got), "please") {
			t.Errorf("%q → %q: «please» debería haberse quitado", in, got)
		}
		if !strings.Contains(got, "Duj") {
			t.Errorf("%q → %q: «ship» debería ser «Duj»", in, got)
		}
	}
}
