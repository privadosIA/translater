package translate

import (
	"reflect"
	"strings"
	"testing"
)

func TestAddSuffix(t *testing.T) {
	tests := []struct {
		name, sentence, suffix, want string
	}{
		{"sin puntuación va antes del punto", "Quiero pan.", "fistro", "Quiero pan, fistro."},
		{"con puntuación va después", "Quiero pan.", "¡Diodenoo!", "Quiero pan. ¡Diodenoo!"},
		{"frase sin puntuación final", "quiero pan", "fistro", "quiero pan, fistro"},
		{"antes de la interrogación", "¿Quieres pan?", "fistro", "¿Quieres pan, fistro?"},
		{"antes de una marca doble", "¡Qué?!", "fistro", "¡Qué, fistro?!"},
		{"antes de puntos suspensivos", "Pues...", "fistro", "Pues, fistro..."},
		{"cierre de comillas", `Dijo "vale."`, "fistro", `Dijo "vale, fistro."`},
		{"el sufijo acaba en punto", "Hola.", "por la gloria de mi madre.", "Hola. por la gloria de mi madre."},
		{"solo puntuación", "!", "fistro", "! fistro"},
		{"cierre sin marca no cuenta", "(hola)", "fistro", "(hola), fistro"},
	}
	for _, tt := range tests {
		if got := addSuffix(tt.sentence, tt.suffix); got != tt.want {
			t.Errorf("%s: addSuffix(%q, %q) = %q, quería %q", tt.name, tt.sentence, tt.suffix, got, tt.want)
		}
	}
}

func TestAddPrefix(t *testing.T) {
	tests := []struct {
		name, meta, sentence, prefix, want string
	}{
		{"no cierra frase: minúscula", "", "Quiero pan.", "Mira, fistro,", "Mira, fistro, quiero pan."},
		{"cierra frase: se conserva", "", "Quiero pan.", "¡Diodenoo!", "¡Diodenoo! Quiero pan."},
		{"cierra con punto", "", "Quiero pan.", "Pues nada.", "Pues nada. Quiero pan."},
		{"preserve_case false", `, "preserve_case": false`, "Quiero pan.", "Mira,", "Mira, Quiero pan."},
		{"frase que empieza por signo", "", "¿Quieres pan?", "Mira,", "Mira, ¿quieres pan?"},
		{"sigla no se baja", "", "ONU dice que sí.", "Mira,", "Mira, ONU dice que sí."},
		{"ya en minúscula", "", "quiero pan", "Mira,", "Mira, quiero pan"},
		{"eñe y tildes", "", "Ñandú rápido.", "Mira,", "Mira, ñandú rápido."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &run{t: mkTrMeta(t, tt.meta, "")}
			if got := r.addPrefix(tt.sentence, tt.prefix); got != tt.want {
				t.Errorf("addPrefix(%q, %q) = %q, quería %q", tt.sentence, tt.prefix, got, tt.want)
			}
		})
	}
}

func TestAddPrefixOnLexicalSpan(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"hola": "jarl", "sigla": "ONU"}`)
	got, err := tr.Translate("Hola amigo.", Options{Seed: seed(1)})
	if err != nil || got != "Jarl amigo." {
		t.Fatalf("base: %q, %v", got, err)
	}

	r := &run{t: tr, rng: newRNG(seed(1)), intensity: 3}
	text, err := r.lexical("Hola amigo.")
	if err != nil {
		t.Fatal(err)
	}
	text = r.addPrefix(text, "Mira,")
	if got := r.restore(text); got != "Mira, jarl amigo." {
		t.Errorf("con prefijo: %q, quería \"Mira, jarl amigo.\"", got)
	}

	// Una sustitución en siglas no se baja.
	r = &run{t: tr, rng: newRNG(seed(1)), intensity: 3}
	text, _ = r.lexical("Sigla aquí.")
	text = r.addPrefix(text, "Mira,")
	if got := r.restore(text); got != "Mira, ONU aquí." {
		t.Errorf("sigla: %q", got)
	}
}

func TestAddPrefixDoesNotLowerProtectedText(t *testing.T) {
	r := &run{t: mkTr(t, ""), rng: newRNG(seed(1)), intensity: 3}
	text, err := r.protect("123 pan.")
	if err != nil {
		t.Fatal(err)
	}
	text = r.addPrefix(text, "Mira,")
	if got := r.restore(text); got != "Mira, 123 pan." {
		t.Errorf("%q", got)
	}
}

func TestMiddleGaps(t *testing.T) {
	tests := []struct {
		in   string
		want []string // texto que empieza en cada hueco
	}{
		{"Quiero pan caliente", []string{"pan caliente", "caliente"}},
		{"Hola.", nil},
		{"Quiero pan, caliente", []string{"pan, caliente"}},
		{"anti-ciclón fuerte", []string{"fuerte"}},
		{"a  b", []string{"b"}},
		{"", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, g := range middleGaps(tt.in) {
			got = append(got, tt.in[g:])
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("middleGaps(%q) = %q, quería %q", tt.in, got, tt.want)
		}
	}
}

func TestMiddleGapsAreMarkerAware(t *testing.T) {
	r := &run{t: mkTr(t, ""), rng: newRNG(seed(1)), intensity: 3}
	text, err := r.protect("ver https://example.org ya")
	if err != nil {
		t.Fatal(err)
	}
	gaps := middleGaps(text)
	if len(gaps) != 2 {
		t.Fatalf("la URL cuenta como un solo elemento: huecos %v en %q", gaps, text)
	}
}

// Los textos de los tests de densidad usan inyectores fáciles de contar.
const densityBlocks = `"injectors": {"prefix": ["PRE!"], "middle": ["MID"], "suffix": ["SUF!"]}`

const densityText = "Quiero pan caliente. ¿Vienes conmigo ahora? Vale ya mismo."

func counts(s string) (pre, mid, suf int) {
	return strings.Count(s, "PRE!"), strings.Count(s, "MID"), strings.Count(s, "SUF!")
}

func TestDensityLevel1(t *testing.T) {
	tr := mkTr(t, densityBlocks)
	some := false
	for s := uint64(0); s < 200; s++ {
		pre, mid, suf := counts(mustTranslate(t, tr, densityText, 1, s))
		if pre+mid+suf > 1 {
			t.Fatalf("semilla %d: más de un inyector en el nivel 1", s)
		}
		if mid != 0 {
			t.Fatalf("semilla %d: hay middle en el nivel 1", s)
		}
		some = some || pre+suf == 1
	}
	if !some {
		t.Error("el nivel 1 nunca inserta nada en 200 semillas")
	}
}

func TestDensityLevel2(t *testing.T) {
	tr := mkTr(t, densityBlocks)
	both := false
	for s := uint64(0); s < 200; s++ {
		pre, mid, suf := counts(mustTranslate(t, tr, densityText, 2, s))
		if pre > 1 || suf > 1 || mid != 0 {
			t.Fatalf("semilla %d: prefix %d, middle %d, suffix %d", s, pre, mid, suf)
		}
		both = both || (pre == 1 && suf == 1)
	}
	if !both {
		t.Error("el nivel 2 nunca inserta prefijo y sufijo a la vez en 200 semillas")
	}
}

func TestDensityHighLevelsWorkPerSentence(t *testing.T) {
	tr := mkTr(t, densityBlocks)
	for _, level := range []int{3, 4, 5} {
		multi := false
		for s := uint64(0); s < 200 && !multi; s++ {
			pre, _, suf := counts(mustTranslate(t, tr, densityText, level, s))
			multi = pre >= 2 || suf >= 2
		}
		if !multi {
			t.Errorf("nivel %d: nunca hay inyectores en dos frases distintas en 200 semillas", level)
		}
	}
}

func TestMiddleOnlyFromLevel3(t *testing.T) {
	tr := mkTr(t, densityBlocks)
	for level := 1; level <= 5; level++ {
		found := false
		for s := uint64(0); s < 200; s++ {
			_, mid, _ := counts(mustTranslate(t, tr, densityText, level, s))
			found = found || mid > 0
		}
		if found != (level >= 3) {
			t.Errorf("nivel %d: aparece middle = %v", level, found)
		}
	}
}

func TestDensityGrowsWithIntensity(t *testing.T) {
	tr := mkTr(t, densityBlocks)
	var mean [6]float64
	const n = 500
	for level := 1; level <= 5; level++ {
		total := 0
		for s := uint64(0); s < n; s++ {
			pre, mid, suf := counts(mustTranslate(t, tr, densityText, level, s))
			total += pre + mid + suf
		}
		mean[level] = float64(total) / n
	}
	for level := 2; level <= 5; level++ {
		if mean[level] <= mean[level-1] {
			t.Errorf("la densidad no crece del nivel %d al %d: %v", level-1, level, mean[1:])
		}
	}
}

func TestEmptyInjectorLists(t *testing.T) {
	tr := mkTr(t, `"injectors": {"suffix": ["SUF!"]}`)
	for s := uint64(0); s < 200; s++ {
		pre, mid, _ := counts(mustTranslate(t, tr, densityText, 5, s))
		if pre != 0 || mid != 0 {
			t.Fatalf("semilla %d: hay prefix o middle sin tenerlos el paquete", s)
		}
	}

	// Los tipos que faltan no ceden su probabilidad a los que hay: el nivel 2
	// con solo sufijos inserta menos que con las tres listas.
	only, full := 0, 0
	trFull := mkTr(t, densityBlocks)
	for s := uint64(0); s < 300; s++ {
		_, _, a := counts(mustTranslate(t, tr, densityText, 2, s))
		_, _, b := counts(mustTranslate(t, trFull, densityText, 2, s))
		only += a
		full += b
	}
	if diff := only - full; diff < -40 || diff > 40 {
		t.Errorf("la probabilidad del sufijo no debería depender de las otras listas: %d frente a %d", only, full)
	}
}

func TestNoInjectorsLeavesTextUntouched(t *testing.T) {
	tr := mkTr(t, "")
	for level := 1; level <= 5; level++ {
		if got := mustTranslate(t, tr, densityText, level, 1); got != densityText {
			t.Errorf("nivel %d: %q", level, got)
		}
	}
}

func TestSingleWordSentenceHasNoMiddle(t *testing.T) {
	tr := mkTr(t, `"injectors": {"middle": ["MID"]}`)
	for s := uint64(0); s < 200; s++ {
		if got := mustTranslate(t, tr, "Hola. Vale.", 5, s); strings.Contains(got, "MID") {
			t.Fatalf("semilla %d: %q", s, got)
		}
	}
}

func TestMiddleStaysBetweenWords(t *testing.T) {
	tr := mkTr(t, `"injectors": {"middle": ["MID"]}`)
	seen := map[string]bool{}
	for s := uint64(0); s < 200; s++ {
		got := mustTranslate(t, tr, "Quiero pan caliente", 4, s)
		switch got {
		case "Quiero pan caliente", "Quiero MID pan caliente", "Quiero pan MID caliente":
			seen[got] = true
		default:
			t.Fatalf("semilla %d: posición inesperada: %q", s, got)
		}
	}
	if !seen["Quiero MID pan caliente"] || !seen["Quiero pan MID caliente"] {
		t.Errorf("deberían verse las dos posiciones: %v", seen)
	}
}

func TestMiddleNeverSplitsSubstitutedExpression(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"adiós": "hasta luego, Lucas"}, "injectors": {"middle": ["MID"]}`)
	for s := uint64(0); s < 200; s++ {
		got := mustTranslate(t, tr, "Adiós amigo mío", 5, s)
		if !strings.Contains(got, "Hasta luego, Lucas") {
			t.Fatalf("semilla %d: la expresión se ha partido: %q", s, got)
		}
	}
}

func TestMiddleNeverSplitsProtectedText(t *testing.T) {
	tr := mkTr(t, `"injectors": {"middle": ["MID"]}`)
	for s := uint64(0); s < 200; s++ {
		got := mustTranslate(t, tr, "Mira https://example.org/a?b=1 ahora mismo, ana@example.org y 3,50 euros", 5, s)
		for _, keep := range []string{"https://example.org/a?b=1", "ana@example.org", "3,50"} {
			if !strings.Contains(got, keep) {
				t.Fatalf("semilla %d: se ha partido %q en %q", s, keep, got)
			}
		}
	}
}

func TestInjectionIsDeterministicWithSeed(t *testing.T) {
	tr := mkTr(t, `"wildcards": {"a": ["x", "y", "z"]}, "injectors": {"prefix": ["{a} P,"], "middle": ["{a}"], "suffix": ["{a}"]}`)
	for s := uint64(0); s < 50; s++ {
		if a, b := mustTranslate(t, tr, densityText, 5, s), mustTranslate(t, tr, densityText, 5, s); a != b {
			t.Fatalf("semilla %d: %q != %q", s, a, b)
		}
	}
}
