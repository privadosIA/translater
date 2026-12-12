package character

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

// memStore es un almacén en memoria que cuenta cuántas veces se le pide guardar.
type memStore struct {
	mu       sync.Mutex
	saved    map[string][]byte
	calls    atomic.Int32 // llamadas a Save
	replaces atomic.Int32 // llamadas a Replace
	removes  atomic.Int32 // llamadas a Remove
	err      error        // si no es nil, Save, Replace y Remove fallan con él
}

func (m *memStore) Save(id string, data []byte) error {
	m.calls.Add(1)
	if m.err != nil {
		return m.err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saved == nil {
		m.saved = map[string][]byte{}
	}
	if _, ok := m.saved[id]; ok {
		return ErrExists
	}
	m.saved[id] = data
	return nil
}

func packFor(id string) []byte {
	return []byte(pack(metaWith("id", `"`+id+`"`), `"direct_map": {"hola": "jarl"}`))
}

func seriesCatalog(t *testing.T, ids ...string) *Catalog {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, id := range ids {
		fsys[id+".json"] = &fstest.MapFile{Data: packFor(id)}
	}
	cat, err := Load(Source{Name: "serie", FS: fsys})
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func idsOf(cat *Catalog) []string {
	var out []string
	for _, c := range cat.List() {
		out = append(out, c.Meta.ID)
	}
	return out
}

func TestCreateIsVisibleImmediately(t *testing.T) {
	cat := seriesCatalog(t, "chiquito", "klingon")
	st := &memStore{}

	c, err := cat.Create(packFor("yoda"), st, 0)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if c.Meta.ID != "yoda" {
		t.Errorf("personaje devuelto = %q", c.Meta.ID)
	}
	if got, want := idsOf(cat), []string{"chiquito", "klingon", "yoda"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, quería %v", got, want)
	}
	if got, ok := cat.Get("yoda"); !ok || got != c {
		t.Errorf("Get(yoda) = %v, %v", got, ok)
	}
	if cat.Len() != 3 {
		t.Errorf("Len = %d", cat.Len())
	}
	if string(st.saved["yoda"]) != string(packFor("yoda")) {
		t.Error("el almacén debe recibir el JSON tal cual llegó")
	}

	// Se inserta en su sitio, no al final.
	if _, err := cat.Create(packFor("eugenio"), st, 0); err != nil {
		t.Fatal(err)
	}
	if got, want := idsOf(cat), []string{"chiquito", "eugenio", "klingon", "yoda"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, quería %v", got, want)
	}
}

func TestCreateRejectsIDOfSeriesCharacter(t *testing.T) {
	cat := seriesCatalog(t, "chiquito")
	st := &memStore{}
	_, err := cat.Create(packFor("chiquito"), st, 0)
	if !errors.Is(err, ErrIDInUse) || !strings.Contains(err.Error(), "chiquito") {
		t.Fatalf("error = %v, quería ErrIDInUse con el id", err)
	}
	if st.calls.Load() != 0 {
		t.Error("no debería haberse intentado guardar")
	}
	if cat.Len() != 1 {
		t.Errorf("el catálogo cambió: %v", idsOf(cat))
	}
}

func TestCreateRejectsExistingFileNotLoaded(t *testing.T) {
	cat := seriesCatalog(t, "chiquito")
	dir := t.TempDir()
	existing := filepath.Join(dir, "yoda.json")
	if err := os.WriteFile(existing, []byte("contenido original"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := cat.Create(packFor("yoda"), DirStore{Dir: dir}, 0)
	if !errors.Is(err, ErrIDInUse) {
		t.Fatalf("error = %v, quería ErrIDInUse", err)
	}
	if got, _ := os.ReadFile(existing); string(got) != "contenido original" {
		t.Errorf("el archivo existente cambió: %q", got)
	}
	if _, ok := cat.Get("yoda"); ok {
		t.Error("no debe añadirse al catálogo")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("quedaron restos: %v", entries)
	}
}

func TestCreateFailureLeavesNothingBehind(t *testing.T) {
	cat := seriesCatalog(t, "chiquito")
	boom := errors.New("disco lleno")
	if _, err := cat.Create(packFor("yoda"), &memStore{err: boom}, 0); !errors.Is(err, boom) {
		t.Fatalf("error = %v, quería el del almacén", err)
	}
	if cat.Len() != 1 {
		t.Errorf("el catálogo cambió: %v", idsOf(cat))
	}

	// Con un almacén real que falla (carpeta inexistente) tampoco queda nada.
	dir := filepath.Join(t.TempDir(), "no-existe")
	if _, err := cat.Create(packFor("yoda"), DirStore{Dir: dir}, 0); err == nil {
		t.Fatal("quería un error")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("no debería haberse creado la carpeta: %v", err)
	}
	if cat.Len() != 1 {
		t.Errorf("el catálogo cambió: %v", idsOf(cat))
	}
}

func TestCreateReappearsAfterReload(t *testing.T) {
	dir := t.TempDir()
	cat := seriesCatalog(t, "chiquito")
	if _, err := cat.Create(packFor("yoda"), DirStore{Dir: dir}, 0); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Load(Source{Name: "carpeta", FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, ok := reloaded.Get("yoda")
	if !ok {
		t.Fatal("yoda no reaparece al volver a cargar")
	}
	orig, _ := cat.Get("yoda")
	if got.Meta.ID != orig.Meta.ID || !reflect.DeepEqual(got.DirectMap, orig.DirectMap) {
		t.Errorf("el personaje recargado difiere: %+v frente a %+v", got.Meta, orig.Meta)
	}
}

func TestCreateValidationErrors(t *testing.T) {
	cat := seriesCatalog(t, "chiquito")
	st := &memStore{}
	bad := []byte(pack(metaWith("id", `"Yoda Maestro"`), ""))
	_, err := cat.Create(bad, st, 0)
	if err == nil {
		t.Fatal("quería un error de validación")
	}
	var fe *FieldError
	if !errors.As(err, &fe) || fe.Path != "meta.id" || fe.File != "entrada" {
		t.Errorf("error = %v, quería un FieldError de meta.id en «entrada»", err)
	}
	if st.calls.Load() != 0 || cat.Len() != 1 {
		t.Error("un paquete inválido no debe guardarse ni añadirse")
	}
}

func TestCreateNoStoreAndLimits(t *testing.T) {
	cat := seriesCatalog(t, "chiquito")
	if _, err := cat.Create(packFor("yoda"), nil, 0); !errors.Is(err, ErrNoStore) {
		t.Errorf("sin almacén: %v", err)
	}

	st := &memStore{}
	if _, err := cat.Create(packFor("yoda"), st, 2); err != nil {
		t.Fatalf("hay sitio para el segundo: %v", err)
	}
	_, err := cat.Create(packFor("vader"), st, 2)
	if !errors.Is(err, ErrCatalogFull) {
		t.Fatalf("error = %v, quería ErrCatalogFull", err)
	}
	if st.calls.Load() != 1 || cat.Len() != 2 {
		t.Error("con el catálogo lleno no se guarda nada")
	}
	if _, err := cat.Create(packFor("vader"), st, 0); err != nil {
		t.Errorf("max 0 desactiva el límite: %v", err)
	}
}

func TestCreateSameIDConcurrently(t *testing.T) {
	cat := seriesCatalog(t, "chiquito")
	st := &memStore{}
	const n = 10

	var wg sync.WaitGroup
	var ok, dup atomic.Int32
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := cat.Create(packFor("yoda"), st, 0)
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, ErrIDInUse):
				dup.Add(1)
			default:
				t.Errorf("error inesperado: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if ok.Load() != 1 || dup.Load() != n-1 {
		t.Errorf("altas correctas %d y repetidas %d; quería 1 y %d", ok.Load(), dup.Load(), n-1)
	}
	if st.calls.Load() != 1 {
		t.Errorf("se guardó %d veces, quería 1", st.calls.Load())
	}
}

func TestCatalogConcurrentReadsAndWrites(t *testing.T) {
	cat := seriesCatalog(t, "chiquito", "eugenio")
	dir := t.TempDir()
	store := DirStore{Dir: dir}
	const writers, readers = 20, 8

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					list := cat.List()
					if !slices.IsSortedFunc(list, func(a, b *Character) int { return strings.Compare(a.Meta.ID, b.Meta.ID) }) {
						t.Error("List devolvió un orden roto")
						return
					}
					cat.Get("chiquito")
					cat.Len()
				}
			}
		}()
	}

	var wwg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wwg.Add(1)
		go func() {
			defer wwg.Done()
			if _, err := cat.Create(packFor(fmt.Sprintf("pj-%02d", w)), store, 0); err != nil {
				t.Errorf("Create pj-%02d: %v", w, err)
			}
		}()
	}
	wwg.Wait()
	close(stop)
	wg.Wait()

	if cat.Len() != 2+writers {
		t.Errorf("Len = %d, quería %d", cat.Len(), 2+writers)
	}
	for w := 0; w < writers; w++ {
		if _, ok := cat.Get(fmt.Sprintf("pj-%02d", w)); !ok {
			t.Errorf("falta pj-%02d", w)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != writers {
		t.Errorf("archivos en la carpeta = %d, quería %d", len(entries), writers)
	}
}

func (m *memStore) Replace(id string, data []byte) error {
	m.replaces.Add(1)
	if m.err != nil {
		return m.err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saved == nil {
		m.saved = map[string][]byte{}
	}
	m.saved[id] = append([]byte(nil), data...)
	return nil
}

func (m *memStore) Remove(id string) error {
	m.removes.Add(1)
	if m.err != nil {
		return m.err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.saved, id)
	return nil
}
