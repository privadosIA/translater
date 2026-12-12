package character

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
)

var (
	// ErrIDInUse indica que ya hay un personaje con ese id, en el catálogo o
	// como archivo en la carpeta de personajes.
	ErrIDInUse = errors.New("el id ya existe")
	// ErrCatalogFull indica que el catálogo ya tiene el máximo de personajes.
	ErrCatalogFull = errors.New("el catálogo está lleno")
	// ErrNoStore indica que no hay dónde guardar un personaje nuevo.
	ErrNoStore = errors.New("no hay carpeta de personajes configurada")
)

// InvalidError envuelve el error de validación de un paquete rechazado por
// [Catalog.Create], para distinguirlo de un fallo al guardarlo. Err es el error
// de [Parse]: uno o varios [*FieldError] agrupados, o un error de decodificación.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

// Source es una carpeta de paquetes de personaje (archivos *.json en su raíz).
type Source struct {
	// Name identifica el origen en los mensajes de error, p. ej. "embebido" o
	// la ruta de la carpeta externa. Puede estar vacío.
	Name string
	FS   fs.FS
}

// Catalog reúne los personajes cargados. Es seguro para uso concurrente: se
// puede consultar mientras otra goroutine añade personajes con [Catalog.Create].
// Los *Character que devuelve son compartidos y no deben modificarse.
type Catalog struct {
	mu   sync.RWMutex
	list []*Character          // ordenada por id
	byID map[string]*Character // id -> personaje
}

// Load lee y valida todos los paquetes *.json de las fuentes indicadas.
//
// Los problemas de todos los archivos se devuelven juntos. Un meta.id repetido,
// en la misma fuente o en distintas, es un error que nombra los dos archivos.
func Load(sources ...Source) (*Catalog, error) {
	cat := &Catalog{byID: make(map[string]*Character)}
	fileOf := make(map[string]string) // id -> archivo que lo declaró primero
	var errs []error

	for _, src := range sources {
		entries, err := fs.ReadDir(src.FS, ".")
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: no se pueden leer los paquetes: %w", src.Name, err))
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			file := path.Join(src.Name, entry.Name())

			data, err := fs.ReadFile(src.FS, entry.Name())
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", file, err))
				continue
			}
			c, err := Parse(file, data)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if first, dup := fileOf[c.Meta.ID]; dup {
				errs = append(errs, fmt.Errorf("el id %q está repetido en %s y %s", c.Meta.ID, first, file))
				continue
			}
			fileOf[c.Meta.ID] = file
			cat.byID[c.Meta.ID] = c
			cat.list = append(cat.list, c)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	slices.SortFunc(cat.list, func(a, b *Character) int { return strings.Compare(a.Meta.ID, b.Meta.ID) })
	return cat, nil
}

// List devuelve los personajes ordenados por id.
func (c *Catalog) List() []*Character {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.Clone(c.list)
}

// Get devuelve el personaje con ese id; ok es false si no existe.
func (c *Catalog) Get(id string) (char *Character, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	char, ok = c.byID[id]
	return char, ok
}

// Len devuelve cuántos personajes hay.
func (c *Catalog) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.list)
}

// Create valida el paquete data, lo guarda con store y lo añade al catálogo, de
// modo que es visible de inmediato sin reiniciar.
//
// Todo el alta ocurre bajo un único cerrojo, así que dos altas con el mismo id
// no pueden pasar la comprobación a la vez. Los errores son:
//   - [ErrNoStore] si store es nil;
//   - un [*InvalidError] con el error de [Parse] (un [*FieldError] por problema)
//     si el paquete es inválido; en ese caso no se guarda nada;
//   - [ErrIDInUse] si el id existe en el catálogo o ya hay un archivo con su
//     nombre, que no se toca;
//   - [ErrCatalogFull] si ya hay max personajes (max <= 0 desactiva el límite);
//   - el error de store si falla al guardar, y entonces el catálogo no cambia.
func (c *Catalog) Create(data []byte, store Store, max int) (*Character, error) {
	if store == nil {
		return nil, ErrNoStore
	}
	// Se valida fuera del cerrojo: es lo más caro y no toca el catálogo.
	ch, err := Parse("entrada", data)
	if err != nil {
		return nil, &InvalidError{Err: err}
	}
	id := ch.Meta.ID

	c.mu.Lock()
	defer c.mu.Unlock()

	if _, dup := c.byID[id]; dup {
		return nil, fmt.Errorf("%w: %q", ErrIDInUse, id)
	}
	if max > 0 && len(c.list) >= max {
		return nil, fmt.Errorf("%w (máximo %d)", ErrCatalogFull, max)
	}
	if err := store.Save(id, data); err != nil {
		if errors.Is(err, ErrExists) {
			return nil, fmt.Errorf("%w: %q (ya hay un archivo con ese nombre)", ErrIDInUse, id)
		}
		return nil, err
	}

	if c.byID == nil {
		c.byID = make(map[string]*Character)
	}
	c.byID[id] = ch
	at := sort.Search(len(c.list), func(i int) bool { return c.list[i].Meta.ID >= id })
	c.list = slices.Insert(c.list, at, ch)
	return ch, nil
}
