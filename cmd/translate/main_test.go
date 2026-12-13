package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exec ejecuta el comando con los argumentos y la entrada dados.
func exec(args []string, stdin string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestTextAsArguments(t *testing.T) {
	code, out, errOut := exec([]string{"-character", "chiquito", "-seed", "1", "hola", "amigo"}, "")
	if code != 0 || errOut != "" {
		t.Fatalf("código %d, stderr %q", code, errOut)
	}
	if !strings.HasSuffix(out, "\n") || strings.TrimSpace(out) == "" {
		t.Errorf("salida inesperada: %q", out)
	}
	if strings.Count(out, "\n") != 1 {
		t.Errorf("debería ser una sola línea: %q", out)
	}
}

func TestTextFromStdinMatchesArguments(t *testing.T) {
	_, fromArgs, _ := exec([]string{"-character", "chiquito", "-seed", "1", "hola amigo, no puedo ir"}, "")
	for _, in := range []string{"hola amigo, no puedo ir\n", "hola amigo, no puedo ir", "hola amigo, no puedo ir\r\n"} {
		code, fromStdin, errOut := exec([]string{"-character", "chiquito", "-seed", "1"}, in)
		if code != 0 || errOut != "" {
			t.Fatalf("código %d, stderr %q", code, errOut)
		}
		if fromStdin != fromArgs {
			t.Errorf("entrada %q: %q != %q", in, fromStdin, fromArgs)
		}
	}
}

func TestRepeatableWithSeed(t *testing.T) {
	args := []string{"-character", "chiquito", "-intensity", "5", "-seed", "7", "Hola amigo. ¿Vienes? Vale."}
	_, a, _ := exec(args, "")
	_, b, _ := exec(args, "")
	if a != b {
		t.Errorf("%q != %q", a, b)
	}
}

func TestSeedZeroIsASeed(t *testing.T) {
	args := []string{"-character", "chiquito", "-intensity", "5", "-seed", "0", "Hola amigo. ¿Vienes? Vale."}
	_, a, _ := exec(args, "")
	_, b, _ := exec(args, "")
	if a != b {
		t.Errorf("la semilla 0 también debe repetir el resultado: %q != %q", a, b)
	}
}

func TestDefaultIntensityIsTheCharacters(t *testing.T) {
	// chiquito tiene default_intensity 3.
	_, def, _ := exec([]string{"-character", "chiquito", "-seed", "3", "Hola amigo. ¿Vienes? Vale."}, "")
	_, explicit, _ := exec([]string{"-character", "chiquito", "-intensity", "3", "-seed", "3", "Hola amigo. ¿Vienes? Vale."}, "")
	if def != explicit {
		t.Errorf("%q != %q", def, explicit)
	}
}

func TestList(t *testing.T) {
	code, out, errOut := exec([]string{"-list"}, "")
	if code != 0 || errOut != "" {
		t.Fatalf("código %d, stderr %q", code, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	want := []string{
		"caballeros-ni\tLos caballeros que dicen Ni", "chef-sueco\tChef Sueco", "chiquito\tChiquito", "eugenio\tEugenio", "klingon\tKlingon",
		"pijus-magnificus\tPijus Magnificus", "pipeta\tPipeta", "poncio-pilatos\tPoncio Pilatos", "yoda\tYoda",
	}
	if len(lines) != len(want) {
		t.Fatalf("líneas = %q", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("línea %d = %q, quería %q", i, lines[i], want[i])
		}
	}
}

func writePack(t *testing.T, dir, name, meta string) {
	t.Helper()
	data := `{"schema_version": 1, "meta": ` + meta + `, "direct_map": {"hola": "yo, hola"}}`
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCharacterFromDirectory(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "vader.json", `{"id": "vader", "name": "Vader", "description": "d", "default_intensity": 1}`)

	code, out, errOut := exec([]string{"-dir", dir, "-character", "vader", "-seed", "1", "-intensity", "1", "hola"}, "")
	if code != 0 || errOut != "" {
		t.Fatalf("código %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "yo, hola") {
		t.Errorf("no se tradujo con vader: %q", out)
	}

	_, list, _ := exec([]string{"-dir", dir, "-list"}, "")
	if !strings.Contains(list, "vader\tVader") {
		t.Errorf("el listado no incluye vader: %q", list)
	}
}

func TestInvalidPackInDirectory(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "malo.json", `{"id": "Malo", "name": "M", "description": "d", "default_intensity": 9}`)

	code, out, errOut := exec([]string{"-dir", dir, "-character", "chiquito", "hola"}, "")
	if code == 0 {
		t.Fatal("quería un código distinto de cero")
	}
	if out != "" {
		t.Errorf("stdout debería estar vacío: %q", out)
	}
	for _, want := range []string{"malo.json", "meta.id", "meta.default_intensity"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr no contiene %q: %q", want, errOut)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string // fragmentos de stderr
	}{
		{"personaje inexistente", []string{"-character", "no-existe", "hola"}, []string{"no-existe", "chiquito", "eugenio", "klingon", "yoda"}},
		{"intensidad inválida", []string{"-character", "chiquito", "-intensity", "9", "hola"}, []string{"1 y 5"}},
		{"falta el personaje", []string{"hola"}, []string{"-character", "uso"}},
		{"opción desconocida", []string{"-nada"}, []string{"-nada"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := exec(tt.args, "")
			if code != exitUsage {
				t.Errorf("código = %d, quería %d", code, exitUsage)
			}
			if out != "" {
				t.Errorf("stdout debería estar vacío: %q", out)
			}
			for _, want := range tt.want {
				if !strings.Contains(errOut, want) {
					t.Errorf("stderr no contiene %q: %q", want, errOut)
				}
			}
		})
	}
}

func TestHelpSucceeds(t *testing.T) {
	code, out, errOut := exec([]string{"-h"}, "")
	if code != 0 || out != "" || !strings.Contains(errOut, "uso:") {
		t.Errorf("código %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestEmptyStdin(t *testing.T) {
	code, out, _ := exec([]string{"-character", "chiquito"}, "")
	if code != 0 || out != "\n" {
		t.Errorf("código %d, stdout %q", code, out)
	}
}

func TestCopyOfASeriesCharacterInTheFolderIsUsed(t *testing.T) {
	dir := t.TempDir()
	data := `{"schema_version": 1, "meta": {"id": "chiquito", "name": "Copia", "description": "d", "default_intensity": 1}, "direct_map": {"hola": "zzzcopia"}}`
	if err := os.WriteFile(filepath.Join(dir, "chiquito.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := exec([]string{"-dir", dir, "-character", "chiquito", "-intensity", "1", "-seed", "1", "hola"}, "")
	if code != 0 || errOut != "" {
		t.Fatalf("código %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "zzzcopia") {
		t.Errorf("debería traducir con la copia de la carpeta y no con la de serie: %q", out)
	}

	_, list, _ := exec([]string{"-dir", dir, "-list"}, "")
	if strings.Count(list, "chiquito\t") != 1 || !strings.Contains(list, "chiquito\tCopia") {
		t.Errorf("el listado debe mostrar chiquito una sola vez, con el nombre de la copia: %q", list)
	}
}
