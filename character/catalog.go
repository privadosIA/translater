package character

import (
	"crypto/sha256"
	"encoding/hex"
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
	// ErrNotFound indica que no hay ningún personaje con ese id.
	ErrNotFound = errors.New("personaje no encontrado")
	// ErrPreconditionFailed indica que el personaje ha cambiado desde que se
	// obtuvo la huella con la que se pretendía sustituirlo.
	ErrPreconditionFailed = errors.New("el personaje ha cambiado")
	// ErrNoOverride indica que el personaje no tiene una copia que restaurar.
	ErrNoOverride = errors.New("el personaje no tiene copia que restaurar")
)

// InvalidError envuelve el error de validación de un paquete rechazado por
// [Catalog.Create], para distinguirlo de un fallo al guardarlo. Err es el error
// de [Parse]: uno o varios [*FieldError] agrupados, o un error de decodificación.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

// Origin dice de dónde viene un personaje.
type Origin string

const (
	// OriginBuiltin es un personaje de serie, sin copia que lo sustituya.
	OriginBuiltin Origin = "builtin"
	// OriginCustom es un personaje que solo existe en la carpeta externa.
	OriginCustom Origin = "custom"
	// OriginModified es un personaje de serie sustituido por una copia de la carpeta.
	OriginModified Origin = "modified"
)

// ETag devuelve la huella de un paquete: el SHA-256 de su JSON exacto, abreviado
// a 16 caracteres hexadecimales y entre comillas. Cambia cuando cambia el contenido.
func ETag(raw []byte) string {
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// Info es un personaje junto con lo que el catálogo sabe de él.
type Info struct {
	Character *Character
	// Raw es el JSON exacto del paquete en vigor, tal como está en su archivo.
	Raw    []byte
	Origin Origin
	// ETag es la huella de Raw.
	ETag string
}

// Source es una carpeta de paquetes de personaje (archivos *.json en su raíz).
type Source struct {
	// Name identifica el origen en los mensajes de error, p. ej. "embebido" o
	// la ruta de la carpeta externa. Puede estar vacío.
	Name string
	FS   fs.FS
	// Replaces indica que es la carpeta externa y editable: sus paquetes pueden
	// sustituir a los de serie que tengan el mismo id (pasan a ser
	// [OriginModified]) y los demás son [OriginCustom]. Sin Replaces, un id
	// repetido entre fuentes es un error.
	Replaces bool
}

// entry es lo que el catálogo guarda de cada id.
type entry struct {
	char   *Character
	raw    []byte
	origin Origin
	// original es la entrada de serie a la que sustituye una copia (origen modified).
	original *entry
}

func (e *entry) info() Info {
	return Info{Character: e.char, Raw: slices.Clone(e.raw), Origin: e.origin, ETag: ETag(e.raw)}
}

// Catalog reúne los personajes cargados. Es seguro para uso concurrente: se
// puede consultar mientras otra goroutine añade personajes con [Catalog.Create].
// Los *Character que devuelve son compartidos y no deben modificarse.
type Catalog struct {
	mu   sync.RWMutex
	list []*entry          // ordenada por id
	byID map[string]*entry // id -> entrada
}

// Load lee y valida todos los paquetes *.json de las fuentes indicadas.
//
// Los problemas de todos los archivos se devuelven juntos. Un meta.id repetido
// es un error que nombra los dos archivos, salvo que el repetido esté en una
// fuente con [Source.Replaces] y el otro sea de serie: entonces lo sustituye.
func Load(sources ...Source) (*Catalog, error) {
	cat := &Catalog{byID: make(map[string]*entry)}
	type seenAt struct {
		file string
		src  int
	}
	seen := make(map[string]seenAt) // id -> archivo y fuente que lo declararon primero
	var errs []error

	for si, src := range sources {
		entries, err := fs.ReadDir(src.FS, ".")
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: no se pueden leer los paquetes: %w", src.Name, err))
			continue
		}
		for _, de := range entries {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
				continue
			}
			file := path.Join(src.Name, de.Name())

			data, err := fs.ReadFile(src.FS, de.Name())
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", file, err))
				continue
			}
			c, err := Parse(file, data)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			id := c.Meta.ID
			if first, dup := seen[id]; dup {
				cur := cat.byID[id]
				if src.Replaces && first.src != si && cur.origin == OriginBuiltin {
					cat.byID[id] = &entry{char: c, raw: data, origin: OriginModified, original: cur}
					seen[id] = seenAt{file, si}
					continue
				}
				errs = append(errs, fmt.Errorf("el id %q está repetido en %s y %s", id, first.file, file))
				continue
			}
			origin := OriginBuiltin
			if src.Replaces {
				origin = OriginCustom
			}
			seen[id] = seenAt{file, si}
			cat.byID[id] = &entry{char: c, raw: data, origin: origin}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	for _, e := range cat.byID {
		cat.list = append(cat.list, e)
	}
	slices.SortFunc(cat.list, func(a, b *entry) int { return strings.Compare(a.char.Meta.ID, b.char.Meta.ID) })
	return cat, nil
}

// List devuelve los personajes ordenados por id.
func (c *Catalog) List() []*Character {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*Character, len(c.list))
	for i, e := range c.list {
		out[i] = e.char
	}
	return out
}

// Infos devuelve todos los personajes con su origen, su JSON y su huella,
// ordenados por id.
func (c *Catalog) Infos() []Info {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Info, len(c.list))
	for i, e := range c.list {
		out[i] = e.info()
	}
	return out
}

// Get devuelve el personaje con ese id; ok es false si no existe.
func (c *Catalog) Get(id string) (char *Character, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.byID[id]
	if !ok {
		return nil, false
	}
	return e.char, true
}

// Info devuelve el personaje con ese id junto con su origen, su JSON y su
// huella; ok es false si no existe.
func (c *Catalog) Info(id string) (info Info, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.byID[id]
	if !ok {
		return Info{}, false
	}
	return e.info(), true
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
		c.byID = make(map[string]*entry)
	}
	e := &entry{char: ch, raw: slices.Clone(data), origin: OriginCustom}
	c.byID[id] = e
	at := sort.Search(len(c.list), func(i int) bool { return c.list[i].char.Meta.ID >= id })
	c.list = slices.Insert(c.list, at, e)
	return ch, nil
}

// etagMatches indica si alguna de las huellas de ifMatch es etag (o es "*").
func etagMatches(ifMatch []string, etag string) bool {
	for _, m := range ifMatch {
		if m == "*" || m == etag {
			return true
		}
	}
	return false
}

// setEntry sustituye en el catálogo la entrada de un id que ya existe,
// conservando su posición. Hay que llamarla con el cerrojo de escritura.
func (c *Catalog) setEntry(e *entry) {
	id := e.char.Meta.ID
	at := sort.Search(len(c.list), func(i int) bool { return c.list[i].char.Meta.ID >= id })
	c.list[at] = e
	c.byID[id] = e
}

// Replace sustituye el personaje id por el paquete data, sin reiniciar, y lo
// guarda con store de forma atómica. El id del paquete debe ser el mismo.
//
// Si ifMatch no está vacío, la sustitución solo se hace si alguna de sus huellas
// es la del paquete actual (o es "*"); sin él, gana la última escritura. Un
// personaje de serie pasa a ser [OriginModified]: store guarda una copia que lo
// sustituye y el original se conserva para [Catalog.Restore]. Los errores son:
//   - [ErrNoStore] si store es nil;
//   - [ErrNotFound] si no hay ningún personaje con ese id;
//   - un [*InvalidError] si el paquete es inválido o su meta.id no es id (con un
//     [*FieldError] en la ruta meta.id);
//   - [ErrPreconditionFailed] si ifMatch no coincide con la huella actual;
//   - el error de store si falla al guardar. En todos los casos el catálogo y el
//     archivo anterior quedan como estaban.
func (c *Catalog) Replace(id string, data []byte, store Store, ifMatch []string) (*Character, error) {
	if store == nil {
		return nil, ErrNoStore
	}
	if _, ok := c.Get(id); !ok {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	// Se valida fuera del cerrojo: es lo más caro y no toca el catálogo.
	ch, err := Parse("entrada", data)
	if err != nil {
		return nil, &InvalidError{Err: err}
	}
	if ch.Meta.ID != id {
		return nil, &InvalidError{Err: &FieldError{
			File: "entrada",
			Path: "meta.id",
			Msg:  fmt.Sprintf("no coincide con el personaje que se modifica (%q): el id no se puede cambiar", id),
		}}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	cur, ok := c.byID[id]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	if len(ifMatch) > 0 && !etagMatches(ifMatch, ETag(cur.raw)) {
		return nil, fmt.Errorf("%w: %q", ErrPreconditionFailed, id)
	}
	if err := store.Replace(id, data); err != nil {
		return nil, err
	}

	next := &entry{char: ch, raw: slices.Clone(data), origin: cur.origin, original: cur.original}
	if cur.origin == OriginBuiltin {
		next.origin, next.original = OriginModified, cur
	}
	c.setEntry(next)
	return ch, nil
}

// Restore devuelve un personaje modificado a su versión de serie: borra su copia
// con store y vuelve a publicar el original conservado.
//
// Los errores son [ErrNoStore] si store es nil, [ErrNotFound] si no hay ningún
// personaje con ese id, [ErrNoOverride] si no está modificado y el error de
// store si falla al borrar, en cuyo caso nada cambia.
func (c *Catalog) Restore(id string, store Store) (*Character, error) {
	if store == nil {
		return nil, ErrNoStore
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	cur, ok := c.byID[id]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	if cur.origin != OriginModified || cur.original == nil {
		return nil, fmt.Errorf("%w: %q", ErrNoOverride, id)
	}
	if err := store.Remove(id); err != nil {
		return nil, err
	}
	c.setEntry(cur.original)
	return cur.original.char, nil
}
