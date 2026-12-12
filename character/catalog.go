package character

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Source es una carpeta de paquetes de personaje (archivos *.json en su raíz).
type Source struct {
	// Name identifica el origen en los mensajes de error, p. ej. "embebido" o
	// la ruta de la carpeta externa. Puede estar vacío.
	Name string
	FS   fs.FS
}

// Catalog reúne los personajes cargados. Es de solo lectura: los *Character
// que devuelve son compartidos y no deben modificarse.
type Catalog struct {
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
	return slices.Clone(c.list)
}

// Get devuelve el personaje con ese id; ok es false si no existe.
func (c *Catalog) Get(id string) (char *Character, ok bool) {
	char, ok = c.byID[id]
	return char, ok
}
