package character

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// ErrExists indica que ya hay un archivo con el nombre del personaje.
var ErrExists = errors.New("ya existe un archivo para ese id")

// fileIDPattern es lo único que se admite como nombre de archivo de un
// personaje: el mismo formato que meta.id, con su longitud máxima.
var fileIDPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// Store guarda en disco los paquetes de los personajes creados en ejecución.
type Store interface {
	// Save guarda data como el paquete del personaje id. Devuelve [ErrExists]
	// si ya hay uno, sin tocarlo.
	Save(id string, data []byte) error
}

// DirStore guarda cada personaje como <id>.json en una carpeta que ya existe.
type DirStore struct {
	Dir string
}

// Save escribe data en un archivo temporal de la misma carpeta y lo publica con
// el nombre <id>.json mediante un enlace duro, que es atómico y falla si el
// nombre ya existe: nunca sobrescribe y nunca deja un archivo a medias.
//
// El id se comprueba antes de tocar el disco. Solo admite minúsculas, dígitos
// y guiones (hasta 64), así que no puede contener separadores de ruta ni puntos.
func (s DirStore) Save(id string, data []byte) (err error) {
	if !fileIDPattern.MatchString(id) {
		return fmt.Errorf("el id %q no es válido como nombre de archivo", id)
	}
	info, err := os.Stat(s.Dir)
	if err != nil {
		return fmt.Errorf("carpeta de personajes: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("carpeta de personajes: %s no es una carpeta", s.Dir)
	}

	// El nombre del temporal empieza por punto y no acaba en .json, así que
	// Load nunca lo confunde con un paquete.
	tmp, err := os.CreateTemp(s.Dir, ".tmp-"+id+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if rmErr := os.Remove(tmp.Name()); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) && err == nil {
			err = rmErr
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}

	if err := os.Link(tmp.Name(), filepath.Join(s.Dir, id+".json")); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrExists
		}
		return err
	}
	syncDir(s.Dir)
	return nil
}

// syncDir pide al sistema que escriba la entrada de la carpeta. Es un esfuerzo
// extra para la durabilidad y no un requisito, así que ignora los errores.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}
