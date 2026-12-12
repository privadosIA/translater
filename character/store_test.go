package character

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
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

// --- Replace y Remove ----------------------------------------------------------

func TestDirStoreReplaceOverwritesAtomically(t *testing.T) {
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	if err := st.Save("yoda", []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := st.Replace("yoda", []byte("nuevo")); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "yoda.json")); string(got) != "nuevo" {
		t.Errorf("contenido = %q, quería nuevo", got)
	}
	if names := listDir(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("no deben quedar temporales: %v", names)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(dir, "yoda.json"))
		if perm := info.Mode().Perm(); perm != 0o644 {
			t.Errorf("permisos = %o, quería 644", perm)
		}
	}
}

func TestDirStoreReplaceCreatesWhenMissing(t *testing.T) {
	dir := t.TempDir()
	if err := (DirStore{Dir: dir}).Replace("chiquito", []byte("copia")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "chiquito.json")); string(got) != "copia" {
		t.Errorf("contenido = %q", got)
	}
}

func TestDirStoreSaveStillNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	st.Replace("yoda", []byte("uno"))
	if err := st.Save("yoda", []byte("dos")); !errors.Is(err, ErrExists) {
		t.Errorf("Save sobre un archivo existente = %v, quería ErrExists", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "yoda.json")); string(got) != "uno" {
		t.Errorf("Save no debe tocar el archivo: %q", got)
	}
}

// Quien lea el archivo mientras se sustituye ve siempre el contenido viejo o el
// nuevo entero, nunca uno a medias.
func TestDirStoreReplaceNeverExposesHalfWrittenFiles(t *testing.T) {
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	a := bytes.Repeat([]byte("A"), 256<<10)
	b := bytes.Repeat([]byte("B"), 256<<10)
	if err := st.Replace("yoda", a); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var bad atomic.Int32
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				got, err := os.ReadFile(filepath.Join(dir, "yoda.json"))
				if err != nil || (!bytes.Equal(got, a) && !bytes.Equal(got, b)) {
					bad.Add(1)
				}
			}
		}()
	}
	for i := 0; i < 100; i++ {
		next := a
		if i%2 == 0 {
			next = b
		}
		if err := st.Replace("yoda", next); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Errorf("%d lecturas vieron un contenido a medias o ninguno", bad.Load())
	}
}

func TestDirStoreReplaceFailureKeepsThePreviousFile(t *testing.T) {
	dir := t.TempDir()
	// <id>.json es una carpeta: el renombrado falla y no debe quedar ningún temporal.
	if err := os.Mkdir(filepath.Join(dir, "yoda.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (DirStore{Dir: dir}).Replace("yoda", []byte("x")); err == nil {
		t.Fatal("quería un error")
	}
	if names := listDir(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("quedaron restos: %v", names)
	}
}

func TestDirStoreReplaceUnwritableLeavesPreviousIntact(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("los permisos de carpeta no se aplican aquí")
	}
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	st.Replace("yoda", []byte("anterior"))
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if err := st.Replace("yoda", []byte("nuevo")); err == nil {
		t.Fatal("quería un error")
	}
	os.Chmod(dir, 0o755)
	if got, _ := os.ReadFile(filepath.Join(dir, "yoda.json")); string(got) != "anterior" {
		t.Errorf("el archivo anterior cambió: %q", got)
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Errorf("quedaron restos: %v", names)
	}
}

func TestDirStoreRemove(t *testing.T) {
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	st.Save("yoda", []byte("x"))
	st.Save("vader", []byte("y"))

	if err := st.Remove("yoda"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if names := listDir(t, dir); len(names) != 1 || names[0] != "vader.json" {
		t.Errorf("archivos = %v, quería solo vader.json", names)
	}
	if err := st.Remove("yoda"); err != nil {
		t.Errorf("borrar uno que ya no está no es un error: %v", err)
	}
}

func TestDirStoreReplaceAndRemoveRejectUnsafeIDs(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "personajes")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Archivos que un id peligroso podría alcanzar: no deben tocarse.
	for _, name := range []string{"x.json", "secreto.json"} {
		if err := os.WriteFile(filepath.Join(parent, name), []byte("intacto"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bad := []string{"../x", "../../x", "a/b", `a\b`, "/etc/passwd", ".", "..", "", "a\x00b", "A", "a b", "a.json", ".oculto", "../secreto", strings.Repeat("a", 65), "ñandú"}
	st := DirStore{Dir: dir}
	for _, id := range bad {
		if err := st.Replace(id, []byte("x")); err == nil {
			t.Errorf("Replace(%q) debería fallar", id)
		}
		if err := st.Remove(id); err == nil {
			t.Errorf("Remove(%q) debería fallar", id)
		}
	}
	if names := listDir(t, dir); len(names) != 0 {
		t.Errorf("la carpeta debería seguir vacía: %v", names)
	}
	for _, name := range []string{"x.json", "secreto.json"} {
		if got, _ := os.ReadFile(filepath.Join(parent, name)); string(got) != "intacto" {
			t.Errorf("%s fuera de la carpeta cambió: %q", name, got)
		}
	}
}

func TestDirStoreReplaceAndRemoveBadDirectory(t *testing.T) {
	missing := DirStore{Dir: filepath.Join(t.TempDir(), "no-existe")}
	if err := missing.Replace("yoda", nil); err == nil {
		t.Error("Replace con una carpeta inexistente debería fallar")
	}
	if err := missing.Remove("yoda"); err == nil {
		t.Error("Remove con una carpeta inexistente debería fallar")
	}
}

func TestDirStoreReplaceThenLoad(t *testing.T) {
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	st.Save("yoda", packNamed("yoda", "Primero"))
	if err := st.Replace("yoda", packNamed("yoda", "Segundo")); err != nil {
		t.Fatal(err)
	}
	cat, err := Load(Source{Name: dir, FS: os.DirFS(dir), Replaces: true})
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := cat.Get("yoda"); c.Meta.Name != "Segundo" {
		t.Errorf("nombre = %q, quería Segundo", c.Meta.Name)
	}
}
