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

// Store guarda en disco los paquetes de los personajes creados o modificados
// en ejecución.
type Store interface {
	// Save guarda data como el paquete del personaje id. Devuelve [ErrExists]
	// si ya hay uno, sin tocarlo.
	Save(id string, data []byte) error
	// Replace guarda data como el paquete del personaje id, sustituyendo de
	// forma atómica el que hubiera (o creándolo si no hay ninguno).
	Replace(id string, data []byte) error
	// Remove borra el paquete del personaje id. Si ya no está, no es un error.
	Remove(id string) error
}

// DirStore guarda cada personaje como <id>.json en una carpeta que ya existe.
type DirStore struct {
	Dir string
}

// checkTarget comprueba, antes de tocar el disco, que id es un nombre de archivo
// válido (solo minúsculas, dígitos y guiones, hasta 64: sin separadores de ruta
// ni puntos) y que la carpeta existe.
func (s DirStore) checkTarget(id string) error {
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
	return nil
}

// writeTemp escribe data en un archivo temporal de la misma carpeta, ya
// sincronizado y con los permisos definitivos, y devuelve su ruta. El nombre del
// temporal empieza por punto y no acaba en .json, así que Load nunca lo
// confunde con un paquete.
func (s DirStore) writeTemp(id string, data []byte) (string, error) {
	tmp, err := os.CreateTemp(s.Dir, ".tmp-"+id+"-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	fail := func(err error) (string, error) {
		tmp.Close()
		os.Remove(name)
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

// Save escribe data en un archivo temporal de la misma carpeta y lo publica con
// el nombre <id>.json mediante un enlace duro, que es atómico y falla si el
// nombre ya existe: nunca sobrescribe y nunca deja un archivo a medias.
func (s DirStore) Save(id string, data []byte) (err error) {
	if err := s.checkTarget(id); err != nil {
		return err
	}
	tmp, err := s.writeTemp(id, data)
	if err != nil {
		return err
	}
	defer func() {
		if rmErr := os.Remove(tmp); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) && err == nil {
			err = rmErr
		}
	}()

	if err := os.Link(tmp, filepath.Join(s.Dir, id+".json")); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrExists
		}
		return err
	}
	syncDir(s.Dir)
	return nil
}

// Replace escribe data en un archivo temporal y lo coloca como <id>.json con
// [os.Rename], que sustituye de forma atómica el archivo anterior: quien lea
// <id>.json ve siempre el contenido viejo o el nuevo entero, nunca uno a medias,
// y si algo falla el archivo anterior queda como estaba.
func (s DirStore) Replace(id string, data []byte) error {
	if err := s.checkTarget(id); err != nil {
		return err
	}
	tmp, err := s.writeTemp(id, data)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(s.Dir, id+".json")); err != nil {
		os.Remove(tmp)
		return err
	}
	syncDir(s.Dir)
	return nil
}

// Remove borra <id>.json. Si el archivo ya no está, no es un error.
func (s DirStore) Remove(id string) error {
	if err := s.checkTarget(id); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.Dir, id+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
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
