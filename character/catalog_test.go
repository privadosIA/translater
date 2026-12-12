package character

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// file devuelve un paquete válido con ese id.
func file(id string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(pack(metaWith("id", `"`+id+`"`), ""))}
}

func ids(list []*Character) []string {
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.Meta.ID
	}
	return out
}

func TestLoadListAndGet(t *testing.T) {
	embedded := fstest.MapFS{
		"eugenio.json":  file("eugenio"),
		"chiquito.json": file("chiquito"),
		"notas.txt":     {Data: []byte("no es un paquete")},
		"sub/otro.json": file("ignorado"), // las subcarpetas no se recorren
	}
	cat, err := Load(Source{Name: "embebido", FS: embedded})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, want := ids(cat.List()), []string{"chiquito", "eugenio"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, quería %v", got, want)
	}
	c, ok := cat.Get("eugenio")
	if !ok || c.Meta.ID != "eugenio" {
		t.Errorf("Get(eugenio) = %v, %v", c, ok)
	}
}

func TestGetNotFound(t *testing.T) {
	cat, err := Load(Source{FS: fstest.MapFS{"a.json": file("a")}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c, ok := cat.Get("no-existe"); ok || c != nil {
		t.Errorf("Get(no-existe) = %v, %v; quería nil, false", c, ok)
	}
}

func TestListReturnsACopy(t *testing.T) {
	cat, err := Load(Source{FS: fstest.MapFS{"a.json": file("a"), "b.json": file("b")}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	l := cat.List()
	l[0], l[1] = l[1], l[0]
	if got := ids(cat.List()); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("modificar el resultado de List alteró el catálogo: %v", got)
	}
}

func TestLoadExternalSource(t *testing.T) {
	embedded := fstest.MapFS{"chiquito.json": file("chiquito")}
	external := fstest.MapFS{"yoda.json": file("yoda")}

	cat, err := Load(Source{Name: "embebido", FS: embedded}, Source{Name: "/personajes", FS: external})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, want := ids(cat.List()), []string{"chiquito", "yoda"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, quería %v", got, want)
	}
}

func TestLoadDuplicateID(t *testing.T) {
	tests := []struct {
		name    string
		sources []Source
		want    []string
	}{
		{
			name: "entre fuentes con el mismo nombre de archivo",
			sources: []Source{
				{Name: "embebido", FS: fstest.MapFS{"chiquito.json": file("chiquito")}},
				{Name: "/personajes", FS: fstest.MapFS{"chiquito.json": file("chiquito")}},
			},
			want: []string{`"chiquito"`, "embebido/chiquito.json", "/personajes/chiquito.json"},
		},
		{
			name: "dentro de la misma fuente",
			sources: []Source{
				{Name: "dir", FS: fstest.MapFS{"a.json": file("mismo"), "b.json": file("mismo")}},
			},
			want: []string{`"mismo"`, "dir/a.json", "dir/b.json"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cat, err := Load(tt.sources...)
			if err == nil {
				t.Fatal("quería un error por id repetido")
			}
			if cat != nil {
				t.Error("con error no debería devolverse catálogo")
			}
			for _, frag := range tt.want {
				if !strings.Contains(err.Error(), frag) {
					t.Errorf("error %q no contiene %q", err, frag)
				}
			}
		})
	}
}

func TestLoadReportsEveryInvalidFile(t *testing.T) {
	src := Source{Name: "dir", FS: fstest.MapFS{
		"ok.json":    file("ok"),
		"mal1.json":  {Data: []byte(`{"schema_version": 2}`)},
		"mal2.json":  {Data: []byte(`{"schema_version": 1}`)},
		"roto.json":  {Data: []byte(`{`)},
		"otro.json":  file("otro"),
		"nota.jsonx": {Data: []byte(`{`)}, // otra extensión: se ignora
	}}
	_, err := Load(src)
	if err == nil {
		t.Fatal("quería un error")
	}
	for _, name := range []string{"dir/mal1.json", "dir/mal2.json", "dir/roto.json"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("el error no nombra %s: %q", name, err)
		}
	}
	if strings.Contains(err.Error(), "ok.json") || strings.Contains(err.Error(), "nota.jsonx") {
		t.Errorf("el error nombra archivos que no fallan: %q", err)
	}
}

func TestLoadUnreadableSource(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-existe")
	_, err := Load(Source{Name: missing, FS: os.DirFS(missing)})
	if err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("error = %v, quería uno que nombre %s", err, missing)
	}
}

func TestLoadWithoutSources(t *testing.T) {
	cat, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cat.List()) != 0 {
		t.Errorf("List = %v, quería vacío", ids(cat.List()))
	}
}
