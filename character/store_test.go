package character

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func listDir(t *testing.T, dir string) []string {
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

func TestDirStoreSave(t *testing.T) {
	dir := t.TempDir()
	data := []byte(pack(metaWith("id", `"yoda"`), ""))
	if err := (DirStore{Dir: dir}).Save("yoda", data); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "yoda.json"))
	if err != nil || string(got) != string(data) {
		t.Fatalf("contenido = %q, %v", got, err)
	}
	if names := listDir(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("la carpeta debería tener solo yoda.json, tiene %v", names)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(dir, "yoda.json"))
		if perm := info.Mode().Perm(); perm != 0o644 {
			t.Errorf("permisos = %o, quería 644", perm)
		}
	}
}

func TestDirStoreNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "yoda.json")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := (DirStore{Dir: dir}).Save("yoda", []byte("nuevo"))
	if !errors.Is(err, ErrExists) {
		t.Fatalf("error = %v, quería ErrExists", err)
	}
	if got, _ := os.ReadFile(existing); string(got) != "original" {
		t.Errorf("el archivo existente cambió: %q", got)
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Errorf("quedaron restos en la carpeta: %v", names)
	}
}

func TestDirStoreRejectsUnsafeIDsBeforeTouchingDisk(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "personajes")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bad := []string{
		"../x", "../../x", "a/b", `a\b`, "/etc/passwd", ".", "..", "", "a\x00b", "A", "a b",
		"a.json", ".oculto", "x/../y", strings.Repeat("a", 65), "ñandú",
	}
	for _, id := range bad {
		if err := (DirStore{Dir: dir}).Save(id, []byte("x")); err == nil {
			t.Errorf("Save(%q) debería fallar", id)
		}
	}
	if names := listDir(t, dir); len(names) != 0 {
		t.Errorf("la carpeta debería seguir vacía: %v", names)
	}
	if names := listDir(t, parent); len(names) != 1 || names[0] != "personajes" {
		t.Errorf("no debe escribirse fuera de la carpeta: %v", names)
	}
}

func TestDirStoreAcceptsEdgeValidIDs(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"a", "-", "yoda-2", strings.Repeat("a", 64)} {
		if err := (DirStore{Dir: dir}).Save(id, []byte("{}")); err != nil {
			t.Errorf("Save(%q): %v", id, err)
		}
	}
}

func TestDirStoreBadDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := (DirStore{Dir: filepath.Join(dir, "no-existe")}).Save("yoda", nil); err == nil {
		t.Error("una carpeta inexistente debería fallar")
	}
	file := filepath.Join(dir, "archivo")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (DirStore{Dir: file}).Save("yoda", nil); err == nil {
		t.Error("una ruta que no es carpeta debería fallar")
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Errorf("no deberían crearse archivos: %v", names)
	}
}

func TestDirStoreUnwritableLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("los permisos de carpeta no se aplican aquí")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if err := (DirStore{Dir: dir}).Save("yoda", []byte("x")); err == nil {
		t.Fatal("quería un error")
	}
	if names := listDir(t, dir); len(names) != 0 {
		t.Errorf("quedaron restos: %v", names)
	}
}

func TestDirStoreRoundTripWithLoad(t *testing.T) {
	dir := t.TempDir()
	data := []byte(pack(metaWith("id", `"yoda"`), `"direct_map": {"hola": "jarl"}`))
	if err := (DirStore{Dir: dir}).Save("yoda", data); err != nil {
		t.Fatal(err)
	}
	cat, err := Load(Source{Name: dir, FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	c, ok := cat.Get("yoda")
	if !ok || len(c.DirectMap) != 1 {
		t.Errorf("el personaje guardado no se recupera: %v, %v", c, ok)
	}
}

func TestDirStoreTempFilesAreNotPackages(t *testing.T) {
	dir := t.TempDir()
	// Un temporal abandonado no debe cargarse como paquete.
	if err := os.WriteFile(filepath.Join(dir, ".tmp-yoda-123"), []byte("basura"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := Load(Source{FS: os.DirFS(dir)})
	if err != nil || len(cat.List()) != 0 {
		t.Errorf("Load = %v, %v", cat, err)
	}
}
