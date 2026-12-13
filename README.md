# translater

Traductor de textos "al estilo de" personajes y jergas (Chiquito, Eugenio, Yoda, el Chef Sueco, Pipeta, Poncio Pilatos...).
Un motor genérico en Go aplica las reglas de un paquete JSON por personaje:
añadir un personaje es añadir un archivo, sin tocar el motor.

## Probar un personaje

```sh
go run ./cmd/translate -list                                   # personajes disponibles
go run ./cmd/translate -character chiquito -intensity 3 -seed 1 "Hola amigo, no puedo ir"
echo "Sí, hola amigo" | go run ./cmd/translate -character klingon
echo "Tú eres fuerte." | go run ./cmd/translate -character yoda -intensity 3
go run ./cmd/translate -dir ./mis-personajes -character yoda "hola"   # JSON propios, sin recompilar
```

`-intensity` va de 1 a 5 (por defecto, la del personaje) y `-seed` repite el
resultado; sin semilla, cada ejecución es distinta. El formato de un personaje
está en [docs/formato-personaje.md](docs/formato-personaje.md) y el
funcionamiento del motor en [docs/traduccion.md](docs/traduccion.md).

## API HTTP

```sh
mkdir -p mis-personajes
TRANSLATER_ADMIN_TOKEN=un-token-de-16-o-mas-caracteres go run ./cmd/api -dir ./mis-personajes
```

```sh
curl -s localhost:8080/api/characters
curl -s localhost:8080/api/translate -H 'Content-Type: application/json' \
  -d '{"character": "chiquito", "text": "Hola amigo", "intensity": 3, "seed": 1}'
```

Sin `TRANSLATER_ADMIN_TOKEN` el servidor es de solo lectura. Con él se pueden
comprobar y crear personajes en caliente (`Authorization: Bearer <token>`). Las
rutas, los errores y la seguridad están en [docs/api.md](docs/api.md).

Con el servidor en marcha, <http://127.0.0.1:8080/api/docs> abre la **documentación
interactiva** (Swagger UI): permite probar cada ruta, también las de escritura con
«Authorize», y funciona sin internet. El contrato OpenAPI está en
`/api/openapi.json`.

## Flujo de trabajo

El proyecto se desarrolla con [OpenSpec](https://github.com/Fission-AI/OpenSpec):
cada cambio empieza como una propuesta (proposal, specs, design y tasks), se
revisa, se implementa y se archiva en las specs principales. Esa carpeta de trabajo
(`openspec/`) vive en el repositorio de desarrollo y **no se publica aquí**; lo que
hay en este repositorio es el resultado: el código, los tests y la documentación de
`docs/`.

## Hoja de ruta

1. `character-schema`: formato JSON del personaje, validación y catálogo.
2. `transform-engine`: motor de transformación con intensidad 1-5.
3. `http-api-demo`: API HTTP y página web de demostración.
4. `character-admin-ui`: comprobar y añadir personajes desde la interfaz.
5. `character-editing`: modificar personajes (los de serie con una copia que se puede restaurar).
6. `openapi-swagger`: contrato OpenAPI y documentación interactiva (Swagger UI).
7. `translate-demo-ui`: pantalla de inicio para traducir, comparar y ver el servidor.
