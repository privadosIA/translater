package character

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// folderCatalog devuelve un catálogo con chiquito y eugenio de serie, una carpeta
// real vacía y su almacén, como en el servidor.
func folderCatalog(t *testing.T) (*Catalog, DirStore, string) {
	t.Helper()
	dir := t.TempDir()
	cat, err := Load(serie(), Source{Name: dir, FS: os.DirFS(dir), Replaces: true})
	if err != nil {
		t.Fatal(err)
	}
	return cat, DirStore{Dir: dir}, dir
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReplaceACreatedCharacter(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	if _, err := cat.Create(packNamed("yoda", "Primero"), st, 0); err != nil {
		t.Fatal(err)
	}
	before, _ := cat.Info("yoda")

	next := packNamed("yoda", "Segundo")
	c, err := cat.Replace("yoda", next, st, nil)
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if c.Meta.Name != "Segundo" {
		t.Errorf("nombre devuelto = %q", c.Meta.Name)
	}
	if got := readFile(t, filepath.Join(dir, "yoda.json")); got != string(next) {
		t.Errorf("archivo = %q", got)
	}
	info, _ := cat.Info("yoda")
	if info.Origin != OriginCustom || !bytes.Equal(info.Raw, next) || info.ETag == before.ETag {
		t.Errorf("info = origen %q, etag %s (antes %s)", info.Origin, info.ETag, before.ETag)
	}
	if got, want := idsOf(cat), []string{"chiquito", "eugenio", "yoda"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, quería %v (misma posición)", got, want)
	}
}

func TestReplaceASeriesCharacterCreatesACopy(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	orig, _ := cat.Info("chiquito")

	next := packNamed("chiquito", "Retocado")
	if _, err := cat.Replace("chiquito", next, st, nil); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, "chiquito.json")); got != string(next) {
		t.Errorf("la copia = %q", got)
	}
	info, _ := cat.Info("chiquito")
	if info.Origin != OriginModified || info.Character.Meta.Name != "Retocado" {
		t.Errorf("info = origen %q, nombre %q", info.Origin, info.Character.Meta.Name)
	}
	if got, _ := cat.Get("chiquito"); got.Meta.Name != "Retocado" {
		t.Errorf("Get = %q", got.Meta.Name)
	}
	if cat.Len() != 2 {
		t.Errorf("Len = %d", cat.Len())
	}
	if !bytes.Equal(orig.Raw, packNamed("chiquito", "De serie")) {
		t.Error("el paquete de serie no se debe haber tocado")
	}
}

func TestReplaceKeepsModifiedOriginAndAllowsRestoreLater(t *testing.T) {
	cat, st, _ := folderCatalog(t)
	cat.Replace("chiquito", packNamed("chiquito", "Uno"), st, nil)
	cat.Replace("chiquito", packNamed("chiquito", "Dos"), st, nil)
	if info, _ := cat.Info("chiquito"); info.Origin != OriginModified || info.Character.Meta.Name != "Dos" {
		t.Fatalf("info = %q %q", info.Origin, info.Character.Meta.Name)
	}
	c, err := cat.Restore("chiquito", st)
	if err != nil || c.Meta.Name != "De serie" {
		t.Errorf("Restore tras dos sustituciones = %v, %v; quería el de serie", c, err)
	}
}

func TestReplaceRejectsADifferentID(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	cat.Create(packNamed("yoda", "Yoda"), st, 0)
	before, _ := cat.Info("yoda")

	_, err := cat.Replace("yoda", packNamed("vader", "Vader"), st, nil)
	var invalid *InvalidError
	var fe *FieldError
	if !errors.As(err, &invalid) || !errors.As(err, &fe) || fe.Path != "meta.id" || fe.File != "entrada" {
		t.Fatalf("error = %v, quería un InvalidError con un FieldError en meta.id", err)
	}
	if !strings.Contains(fe.Msg, "yoda") {
		t.Errorf("el mensaje debería nombrar el id de la ruta: %q", fe.Msg)
	}
	if after, _ := cat.Info("yoda"); after.ETag != before.ETag {
		t.Error("no debe cambiar el catálogo")
	}
	if _, ok := cat.Get("vader"); ok {
		t.Error("no debe aparecer el id nuevo")
	}
	if got := readFile(t, filepath.Join(dir, "yoda.json")); got != string(before.Raw) {
		t.Error("el archivo cambió")
	}
	if _, err := os.Stat(filepath.Join(dir, "vader.json")); !os.IsNotExist(err) {
		t.Error("no debe crearse vader.json")
	}
}

func TestReplaceRejectsAnInvalidPackage(t *testing.T) {
	cat, _, _ := folderCatalog(t)
	st := &memStore{}
	bad := []byte(pack(`{"id": "chiquito", "name": "X", "description": "d", "default_intensity": 9}`, ""))
	_, err := cat.Replace("chiquito", bad, st, nil)
	var invalid *InvalidError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "meta.default_intensity") {
		t.Fatalf("error = %v", err)
	}
	if st.replaces.Load() != 0 {
		t.Error("un paquete inválido no debe llegar al almacén")
	}
	if info, _ := cat.Info("chiquito"); info.Origin != OriginBuiltin {
		t.Errorf("origen = %q", info.Origin)
	}
	// Un JSON mal formado también es inválido.
	if _, err := cat.Replace("chiquito", []byte(`{"schema_version": 1,`), st, nil); !errors.As(err, &invalid) {
		t.Errorf("JSON mal formado: %v", err)
	}
}

func TestReplaceUnknownCharacter(t *testing.T) {
	cat, _, _ := folderCatalog(t)
	st := &memStore{}
	if _, err := cat.Replace("no-existe", packNamed("no-existe", "X"), st, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, quería ErrNotFound", err)
	}
	if _, err := cat.Replace("chiquito", packNamed("chiquito", "X"), nil, nil); !errors.Is(err, ErrNoStore) {
		t.Errorf("sin almacén: %v", err)
	}
	if st.replaces.Load() != 0 {
		t.Error("no debe llegar al almacén")
	}
}

func TestReplaceWithIfMatch(t *testing.T) {
	cat, st, _ := folderCatalog(t)
	cat.Create(packNamed("yoda", "Uno"), st, 0)
	v1, _ := cat.Info("yoda")

	// Huella correcta: se sustituye.
	if _, err := cat.Replace("yoda", packNamed("yoda", "Dos"), st, []string{v1.ETag}); err != nil {
		t.Fatalf("con la huella actual: %v", err)
	}
	v2, _ := cat.Info("yoda")

	// Huella obsoleta: no se sustituye y nada cambia.
	_, err := cat.Replace("yoda", packNamed("yoda", "Tres"), st, []string{v1.ETag})
	if !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("con la huella vieja: %v, quería ErrPreconditionFailed", err)
	}
	if now, _ := cat.Info("yoda"); now.ETag != v2.ETag {
		t.Error("el personaje cambió pese a la huella obsoleta")
	}

	// «*» y una lista con la huella correcta entre otras.
	if _, err := cat.Replace("yoda", packNamed("yoda", "Cuatro"), st, []string{"*"}); err != nil {
		t.Errorf("con *: %v", err)
	}
	v4, _ := cat.Info("yoda")
	if _, err := cat.Replace("yoda", packNamed("yoda", "Cinco"), st, []string{`"x"`, v4.ETag}); err != nil {
		t.Errorf("con una lista que incluye la actual: %v", err)
	}
	// Sin huella gana la última escritura.
	if _, err := cat.Replace("yoda", packNamed("yoda", "Seis"), st, nil); err != nil {
		t.Errorf("sin If-Match: %v", err)
	}
	if info, _ := cat.Info("yoda"); info.Character.Meta.Name != "Seis" {
		t.Errorf("nombre = %q", info.Character.Meta.Name)
	}
}

func TestReplaceFailureLeavesNothingBehind(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	cat.Create(packNamed("yoda", "Uno"), st, 0)
	before, _ := cat.Info("yoda")

	boom := errors.New("disco lleno")
	if _, err := cat.Replace("yoda", packNamed("yoda", "Dos"), &memStore{err: boom}, nil); !errors.Is(err, boom) {
		t.Fatalf("error = %v", err)
	}
	if after, _ := cat.Info("yoda"); after.ETag != before.ETag || after.Origin != OriginCustom {
		t.Error("el catálogo cambió tras un fallo al guardar")
	}

	// Con un almacén real que falla (la carpeta desaparece) tampoco cambia nada.
	broken := DirStore{Dir: filepath.Join(dir, "no-existe")}
	if _, err := cat.Replace("yoda", packNamed("yoda", "Tres"), broken, nil); err == nil {
		t.Fatal("quería un error")
	}
	if names := listDir(t, dir); len(names) != 1 || names[0] != "yoda.json" {
		t.Errorf("restos en la carpeta: %v", names)
	}
	if got := readFile(t, filepath.Join(dir, "yoda.json")); got != string(before.Raw) {
		t.Error("el archivo anterior cambió")
	}
}

func TestReplacedCharacterSurvivesARestart(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	next := packNamed("chiquito", "Retocado")
	cat.Replace("chiquito", next, st, nil)

	reloaded, err := Load(serie(), Source{Name: dir, FS: os.DirFS(dir), Replaces: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	info, _ := reloaded.Info("chiquito")
	if info.Origin != OriginModified || !bytes.Equal(info.Raw, next) {
		t.Errorf("tras reiniciar: origen %q, raw %q", info.Origin, info.Raw)
	}
}

// --- Restore ---------------------------------------------------------------------

func TestRestoreAModifiedCharacter(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	orig, _ := cat.Info("chiquito")
	cat.Replace("chiquito", packNamed("chiquito", "Retocado"), st, nil)

	c, err := cat.Restore("chiquito", st)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if c.Meta.Name != "De serie" {
		t.Errorf("nombre = %q", c.Meta.Name)
	}
	if _, err := os.Stat(filepath.Join(dir, "chiquito.json")); !os.IsNotExist(err) {
		t.Errorf("la copia debería haberse borrado: %v", err)
	}
	info, _ := cat.Info("chiquito")
	if info.Origin != OriginBuiltin || !bytes.Equal(info.Raw, orig.Raw) || info.ETag != orig.ETag {
		t.Errorf("tras restaurar: origen %q, etag %s (original %s)", info.Origin, info.ETag, orig.ETag)
	}
	if got, want := idsOf(cat), []string{"chiquito", "eugenio"}; !slices.Equal(got, want) {
		t.Errorf("List = %v", got)
	}
}

func TestRestoreWithoutACopy(t *testing.T) {
	cat, st, _ := folderCatalog(t)
	cat.Create(packNamed("yoda", "Yoda"), st, 0)
	mem := &memStore{}

	for _, id := range []string{"chiquito", "yoda"} {
		before, _ := cat.Info(id)
		if _, err := cat.Restore(id, mem); !errors.Is(err, ErrNoOverride) {
			t.Errorf("Restore(%s) = %v, quería ErrNoOverride", id, err)
		}
		if after, _ := cat.Info(id); after.ETag != before.ETag || after.Origin != before.Origin {
			t.Errorf("%s cambió", id)
		}
	}
	if mem.removes.Load() != 0 {
		t.Error("no debe llegar al almacén")
	}
	if _, err := cat.Restore("no-existe", mem); !errors.Is(err, ErrNotFound) {
		t.Errorf("inexistente: %v", err)
	}
	if _, err := cat.Restore("chiquito", nil); !errors.Is(err, ErrNoStore) {
		t.Errorf("sin almacén: %v", err)
	}
}

func TestRestoreFailureChangesNothing(t *testing.T) {
	cat, st, _ := folderCatalog(t)
	cat.Replace("chiquito", packNamed("chiquito", "Retocado"), st, nil)
	boom := errors.New("sin permiso")
	if _, err := cat.Restore("chiquito", &memStore{err: boom}); !errors.Is(err, boom) {
		t.Fatalf("error = %v", err)
	}
	if info, _ := cat.Info("chiquito"); info.Origin != OriginModified || info.Character.Meta.Name != "Retocado" {
		t.Error("el personaje cambió pese al fallo")
	}
}

func TestRestoreWorksOnACopyLoadedAtStartup(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "chiquito.json"), packNamed("chiquito", "Copia"), 0o644)
	cat, err := Load(serie(), Source{Name: dir, FS: os.DirFS(dir), Replaces: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Restore("chiquito", DirStore{Dir: dir}); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if info, _ := cat.Info("chiquito"); info.Origin != OriginBuiltin || info.Character.Meta.Name != "De serie" {
		t.Errorf("info = %q %q", info.Origin, info.Character.Meta.Name)
	}
	reloaded, _ := Load(serie(), Source{Name: dir, FS: os.DirFS(dir), Replaces: true})
	if info, _ := reloaded.Info("chiquito"); info.Origin != OriginBuiltin {
		t.Errorf("tras reiniciar: %q", info.Origin)
	}
}

func TestRestoreToleratesAMissingFile(t *testing.T) {
	cat, st, dir := folderCatalog(t)
	cat.Replace("chiquito", packNamed("chiquito", "Retocado"), st, nil)
	os.Remove(filepath.Join(dir, "chiquito.json")) // alguien lo borró a mano
	if _, err := cat.Restore("chiquito", st); err != nil {
		t.Errorf("Restore con el archivo ya borrado: %v", err)
	}
}

func TestRestoredCharacterCanBeModifiedAgain(t *testing.T) {
	cat, st, _ := folderCatalog(t)
	cat.Replace("chiquito", packNamed("chiquito", "Uno"), st, nil)
	cat.Restore("chiquito", st)
	if _, err := cat.Replace("chiquito", packNamed("chiquito", "Dos"), st, nil); err != nil {
		t.Fatal(err)
	}
	if info, _ := cat.Info("chiquito"); info.Origin != OriginModified || info.Character.Meta.Name != "Dos" {
		t.Errorf("info = %q %q", info.Origin, info.Character.Meta.Name)
	}
}

// --- concurrencia -----------------------------------------------------------------

func TestConcurrentReadsReplacesAndRestores(t *testing.T) {
	cat, st, _ := folderCatalog(t)
	cat.Create(packNamed("yoda", "v0"), st, 0)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var torn atomic.Int32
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
				for _, info := range cat.Infos() {
					// Un paquete completo: su huella es la de su JSON y su nombre sale de ese JSON.
					if info.ETag != ETag(info.Raw) || !bytes.Contains(info.Raw, []byte(`"name": "`+info.Character.Meta.Name+`"`)) {
						torn.Add(1)
					}
				}
				cat.Get("chiquito")
				cat.List()
			}
		}()
	}

	var ww sync.WaitGroup
	for w := 0; w < 4; w++ {
		ww.Add(1)
		go func() {
			defer ww.Done()
			for i := 0; i < 40; i++ {
				cat.Replace("chiquito", packNamed("chiquito", fmt.Sprintf("c%d-%d", w, i)), st, nil)
				cat.Replace("yoda", packNamed("yoda", fmt.Sprintf("y%d-%d", w, i)), st, nil)
				if i%7 == 0 {
					cat.Restore("chiquito", st)
				}
			}
		}()
	}
	ww.Wait()
	close(stop)
	wg.Wait()

	if torn.Load() != 0 {
		t.Errorf("%d lecturas vieron un paquete a medias", torn.Load())
	}
	if cat.Len() != 3 {
		t.Errorf("Len = %d, quería 3", cat.Len())
	}
	if got, want := idsOf(cat), []string{"chiquito", "eugenio", "yoda"}; !slices.Equal(got, want) {
		t.Errorf("List = %v", got)
	}
}
