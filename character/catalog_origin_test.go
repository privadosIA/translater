package character

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var etagFormat = regexp.MustCompile(`^"[0-9a-f]{16}"$`)

// packNamed devuelve un paquete válido con ese id y ese nombre, para distinguir versiones.
func packNamed(id, name string) []byte {
	return []byte(pack(`{"id": "`+id+`", "name": "`+name+`", "description": "d", "default_intensity": 3}`, `"direct_map": {"hola": "jarl"}`))
}

func mapFS(files map[string][]byte) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: data}
	}
	return fsys
}

func TestInfoOrigins(t *testing.T) {
	cat := seriesCatalog(t, "chiquito", "eugenio")
	info, ok := cat.Info("chiquito")
	if !ok || info.Origin != OriginBuiltin || info.Character.Meta.ID != "chiquito" {
		t.Fatalf("Info(chiquito) = %+v, %v", info, ok)
	}

	if _, err := cat.Create(packFor("yoda"), &memStore{}, 0); err != nil {
		t.Fatal(err)
	}
	if info, _ := cat.Info("yoda"); info.Origin != OriginCustom {
		t.Errorf("origen de un personaje creado = %q, quería custom", info.Origin)
	}
	if _, ok := cat.Info("no-existe"); ok {
		t.Error("Info de un id inexistente debería dar ok=false")
	}
}

func TestInfoKeepsTheExactJSON(t *testing.T) {
	// Sangrías raras, espacios al final y un salto de línea final: se conserva todo.
	raw := []byte("{\n\t\"schema_version\": 1,   \n  \"meta\": {\"id\": \"yoda\", \"name\": \"Y\", \"description\": \"d\", \"default_intensity\": 1}\n}\n\n")
	cat, err := Load(Source{Name: "serie", FS: mapFS(map[string][]byte{"yoda.json": raw})})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := cat.Info("yoda")
	if !bytes.Equal(info.Raw, raw) {
		t.Errorf("Raw = %q, quería %q", info.Raw, raw)
	}

	// Es una copia: modificarla no cambia el catálogo.
	info.Raw[0] = 'X'
	again, _ := cat.Info("yoda")
	if !bytes.Equal(again.Raw, raw) {
		t.Error("modificar Raw alteró el paquete del catálogo")
	}
}

func TestCreateKeepsTheExactJSON(t *testing.T) {
	data := []byte("{\n  \"schema_version\": 1,\n  \"meta\": {\"id\": \"yoda\", \"name\": \"Y\", \"description\": \"d\", \"default_intensity\": 1}\n}")
	cat := seriesCatalog(t, "chiquito")
	if _, err := cat.Create(data, &memStore{}, 0); err != nil {
		t.Fatal(err)
	}
	data[0] = 'X' // el llamador reutiliza su búfer
	info, _ := cat.Info("yoda")
	if !strings.HasPrefix(string(info.Raw), "{\n  \"schema_version\"") {
		t.Errorf("Raw no es el JSON recibido: %q", info.Raw)
	}
}

func TestETag(t *testing.T) {
	a, b := ETag([]byte("uno")), ETag([]byte("dos"))
	if !etagFormat.MatchString(a) || !etagFormat.MatchString(b) {
		t.Errorf("formato inesperado: %s %s", a, b)
	}
	if a == b {
		t.Error("contenidos distintos deben dar huellas distintas")
	}
	if a != ETag([]byte("uno")) {
		t.Error("el mismo contenido debe dar la misma huella")
	}
	if ETag(nil) == "" {
		t.Error("incluso un contenido vacío tiene huella")
	}
}

func TestInfoETagFollowsContent(t *testing.T) {
	cat, err := Load(Source{FS: mapFS(map[string][]byte{
		"a.json": packNamed("a", "Uno"),
		"b.json": packNamed("b", "Dos"),
		"c.json": packNamed("c", "Uno"), // mismo contenido salvo el id
	})})
	if err != nil {
		t.Fatal(err)
	}
	ia, _ := cat.Info("a")
	ib, _ := cat.Info("b")
	if !etagFormat.MatchString(ia.ETag) || ia.ETag == ib.ETag {
		t.Errorf("huellas: a=%s b=%s", ia.ETag, ib.ETag)
	}
	if ia.ETag != ETag(ia.Raw) {
		t.Errorf("la huella debe ser la de Raw")
	}
}

func TestInfosMatchesListAndIsSorted(t *testing.T) {
	cat := seriesCatalog(t, "klingon", "chiquito", "eugenio")
	infos := cat.Infos()
	list := cat.List()
	if len(infos) != len(list) {
		t.Fatalf("Infos %d y List %d", len(infos), len(list))
	}
	var ids []string
	for i, in := range infos {
		if in.Character != list[i] {
			t.Errorf("posición %d: Infos y List no coinciden", i)
		}
		ids = append(ids, in.Character.Meta.ID)
	}
	if !slices.IsSorted(ids) {
		t.Errorf("Infos no está ordenada por id: %v", ids)
	}
}

// --- 1.2: sustituciones al cargar --------------------------------------------

func serie() Source {
	return Source{Name: "serie", FS: mapFS(map[string][]byte{
		"chiquito.json": packNamed("chiquito", "De serie"),
		"eugenio.json":  packNamed("eugenio", "De serie"),
	})}
}

func TestLoadFolderReplacesSeriesCharacter(t *testing.T) {
	custom := packNamed("chiquito", "Copia de la carpeta")
	folder := Source{Name: "carpeta", Replaces: true, FS: mapFS(map[string][]byte{"chiquito.json": custom})}

	cat, err := Load(serie(), folder)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	info, _ := cat.Info("chiquito")
	if info.Origin != OriginModified || info.Character.Meta.Name != "Copia de la carpeta" {
		t.Errorf("chiquito = origen %q, nombre %q", info.Origin, info.Character.Meta.Name)
	}
	if !bytes.Equal(info.Raw, custom) {
		t.Error("el JSON en vigor debe ser el de la copia")
	}
	if got, _ := cat.Get("chiquito"); got.Meta.Name != "Copia de la carpeta" {
		t.Errorf("Get debe devolver la copia, devuelve %q", got.Meta.Name)
	}
	if other, _ := cat.Info("eugenio"); other.Origin != OriginBuiltin {
		t.Errorf("eugenio no debería cambiar: %q", other.Origin)
	}
	if cat.Len() != 2 {
		t.Errorf("Len = %d, quería 2 (sin duplicados)", cat.Len())
	}
	if got, want := idsOf(cat), []string{"chiquito", "eugenio"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, quería %v", got, want)
	}
}

func TestLoadFolderOnlyPackagesAreCustom(t *testing.T) {
	folder := Source{Name: "carpeta", Replaces: true, FS: mapFS(map[string][]byte{
		"yoda.json":     packNamed("yoda", "Yoda"),
		"chiquito.json": packNamed("chiquito", "Copia"),
	})}
	cat, err := Load(serie(), folder)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := cat.Info("yoda"); info.Origin != OriginCustom {
		t.Errorf("yoda = %q, quería custom", info.Origin)
	}
	if info, _ := cat.Info("chiquito"); info.Origin != OriginModified {
		t.Errorf("chiquito = %q, quería modified", info.Origin)
	}
	if info, _ := cat.Info("eugenio"); info.Origin != OriginBuiltin {
		t.Errorf("eugenio = %q, quería builtin", info.Origin)
	}
}

func TestLoadDuplicateInsideTheFolderIsStillAnError(t *testing.T) {
	folder := Source{Name: "carpeta", Replaces: true, FS: mapFS(map[string][]byte{
		"a.json": packNamed("yoda", "Uno"),
		"b.json": packNamed("yoda", "Dos"),
	})}
	cat, err := Load(serie(), folder)
	if err == nil || cat != nil {
		t.Fatalf("quería un error, hay %v", err)
	}
	for _, want := range []string{`"yoda"`, "carpeta/a.json", "carpeta/b.json"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("el error %q no contiene %q", err, want)
		}
	}
}

func TestLoadDuplicateInsideTheFolderOfASeriesIDIsAnError(t *testing.T) {
	// Dos copias del mismo personaje de serie en la carpeta: ambigüedad, no sustitución.
	folder := Source{Name: "carpeta", Replaces: true, FS: mapFS(map[string][]byte{
		"a.json": packNamed("chiquito", "Uno"),
		"b.json": packNamed("chiquito", "Dos"),
	})}
	_, err := Load(serie(), folder)
	if err == nil || !strings.Contains(err.Error(), "carpeta/a.json") || !strings.Contains(err.Error(), "carpeta/b.json") {
		t.Fatalf("error = %v, quería uno que nombre las dos copias", err)
	}
}

func TestLoadWithoutReplacesStillRejectsDuplicates(t *testing.T) {
	other := Source{Name: "otra", FS: mapFS(map[string][]byte{"chiquito.json": packNamed("chiquito", "Otra")})}
	_, err := Load(serie(), other)
	if err == nil || !strings.Contains(err.Error(), "serie/chiquito.json") || !strings.Contains(err.Error(), "otra/chiquito.json") {
		t.Fatalf("error = %v, quería uno que nombre los dos archivos", err)
	}
}

func TestLoadTwoReplacingFoldersCannotBothReplace(t *testing.T) {
	one := Source{Name: "uno", Replaces: true, FS: mapFS(map[string][]byte{"chiquito.json": packNamed("chiquito", "Uno")})}
	two := Source{Name: "dos", Replaces: true, FS: mapFS(map[string][]byte{"chiquito.json": packNamed("chiquito", "Dos")})}
	if _, err := Load(serie(), one, two); err == nil {
		t.Error("una segunda carpeta no puede sustituir lo que ya sustituyó otra")
	}

	solo := Source{Name: "uno", Replaces: true, FS: mapFS(map[string][]byte{"yoda.json": packNamed("yoda", "Uno")})}
	otra := Source{Name: "dos", Replaces: true, FS: mapFS(map[string][]byte{"yoda.json": packNamed("yoda", "Dos")})}
	if _, err := Load(serie(), solo, otra); err == nil {
		t.Error("un personaje creado en una carpeta no lo sustituye otra carpeta")
	}
}

func TestLoadReplacingFolderCanBeFirstOrOnlySource(t *testing.T) {
	// Sin fuente de serie anterior, todo lo de la carpeta es creado.
	folder := Source{Name: "carpeta", Replaces: true, FS: mapFS(map[string][]byte{"yoda.json": packNamed("yoda", "Yoda")})}
	cat, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := cat.Info("yoda"); info.Origin != OriginCustom {
		t.Errorf("origen = %q, quería custom", info.Origin)
	}
}
