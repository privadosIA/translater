# API HTTP

Todas las rutas cuelgan de `/api`. Las peticiones y respuestas son JSON
(`application/json; charset=utf-8`). Las lecturas y la traducción no necesitan
token; comprobar y crear un personaje sí (ver [Escritura y token](#escritura-y-token)).

Con el servidor en marcha, la **documentación interactiva** está en
<http://127.0.0.1:8080/api/docs> y el contrato OpenAPI en `/api/openapi.json`
(ver [Documentación interactiva](#documentación-interactiva)).

## Arrancar el servidor

```sh
mkdir -p mis-personajes
TRANSLATER_ADMIN_TOKEN=un-token-de-16-o-mas-caracteres go run ./cmd/api -dir ./mis-personajes
```

| Opción | Variable de entorno | Por defecto | Significado |
|---|---|---|---|
| `-addr` | `TRANSLATER_ADDR` | `127.0.0.1:8080` | Dirección en la que escucha. |
| `-dir` | `TRANSLATER_DIR` | (ninguna) | Carpeta donde se guardan los personajes creados y de la que se cargan los añadidos a mano. Debe existir. Sin ella no se pueden crear personajes. |
| `-max-characters` | `TRANSLATER_MAX_CHARACTERS` | `200` | Máximo de personajes del catálogo, los de serie incluidos. |
| (solo entorno) | `TRANSLATER_ADMIN_TOKEN` | (ninguno) | Token de escritura, de al menos 16 caracteres. Sin él, el servidor es de **solo lectura**. |

Una opción de la línea de comandos gana a su variable de entorno. El token solo se
lee del entorno, porque una opción quedaría visible en la lista de procesos.

El servidor se niega a arrancar si una opción no es válida, si la carpeta no
existe, si el token es demasiado corto o si algún paquete de la carpeta es
inválido o repite el `id` de otro (cada error sale con su archivo y su campo).
Con `Ctrl+C` o `SIGTERM` deja de aceptar conexiones, deja terminar las peticiones
en curso durante 10 segundos como máximo y sale con código 0. (`go run` no reenvía
`SIGTERM` al servidor: con `go run` usa `Ctrl+C`, o compila el binario con `go build ./cmd/api`.)

**Los archivos que se coloquen a mano en la carpeta se ven al reiniciar**, no antes.

### Seguridad

- Escucha solo en `127.0.0.1` por defecto. El token viaja en claro por HTTP: para
  exponer el servidor, ponle delante un proxy inverso con **HTTPS** y, si hace
  falta, limitación de ritmo.
- No se envían cabeceras CORS. Para desarrollar con otra aplicación en el
  navegador, usa un proxy (ver más abajo) en lugar de abrir el origen.
- El registro (`log/slog`, en la salida de errores) lleva una línea por petición con
  método, ruta, código, duración e identificador. Nunca incluye cuerpos, cadenas de
  consulta, cabeceras ni el token.

### Desarrollo con Angular

El servidor de desarrollo de Angular reenvía `/api` al servidor Go, así que el
navegador solo habla con un origen y no hace falta CORS. En `proxy.conf.json`:

```json
{
  "/api": { "target": "http://127.0.0.1:8080", "secure": false }
}
```

y `ng serve --proxy-config proxy.conf.json`.

## Formato de los errores

Toda respuesta de error tiene esta forma:

```json
{"error": {"code": "not_found", "message": "personaje no encontrado: \"yoda\""}}
```

Si el error es de validación, `details` lista cada problema con su archivo y la
ruta del campo (la misma que da la carga en Go):

```json
{"error": {"code": "invalid_character", "message": "el paquete no es válido",
  "details": [{"file": "entrada", "path": "meta.default_intensity", "message": "la intensidad debe estar entre 1 y 5 (hay 9)"}]}}
```

Un error interno responde `500` con el código `internal` y un mensaje genérico;
la causa queda en el registro del servidor, junto al `X-Request-Id` de la respuesta.

## Rutas

<!-- Cada ruta registrada en el servidor debe aparecer aquí: lo comprueba un test. -->

| Método y ruta | Acceso | Descripción |
|---|---|---|
| `GET /api/health` | abierto | Estado y modo de escritura. |
| `GET /api/characters` | abierto | Lista los personajes. |
| `GET /api/characters/{id}` | abierto | Detalle de un personaje. |
| `GET /api/characters/{id}/package` | abierto | El JSON exacto de un personaje, con su `ETag`. |
| `POST /api/characters/check` | token | Comprueba un JSON de personaje sin guardarlo. |
| `POST /api/characters` | token | Crea un personaje. |
| `PUT /api/characters/{id}` | token | Modifica un personaje (o crea una copia de uno de serie). |
| `PUT /api/characters/check` | token | Modifica el personaje de id `check` (no es una comprobación). |
| `DELETE /api/characters/{id}/override` | token | Restaura un personaje modificado a su versión de serie. |
| `POST /api/translate` | abierto | Traduce un texto con un personaje. |
| `GET /api/openapi.json` | abierto | El contrato OpenAPI 3 de la API. |
| `GET /api/docs` | abierto | La documentación interactiva (Swagger UI). |
| `GET /api/docs/{file}` | abierto | Los ficheros de la documentación interactiva (hojas de estilo, scripts y licencia). |

### `GET /api/health`

```json
{"status": "ok", "characters": 3, "writes_enabled": true, "can_create": true}
```

`writes_enabled` es verdadero si hay token configurado; `can_create` si además
hay carpeta de personajes. Una interfaz puede usarlos para ocultar «Añadir».

### `GET /api/characters`

Los personajes ordenados por `id`. `tags` es siempre una lista, vacía si no hay.

```json
{"characters": [
  {"id": "chiquito", "name": "Chiquito", "description": "…", "default_intensity": 3, "tags": ["humor", "españa"], "origin": "builtin"}
]}
```

### `GET /api/characters/{id}`

```json
{
  "id": "chiquito", "name": "Chiquito", "description": "…", "default_intensity": 3,
  "origin": "builtin",
  "tags": ["humor", "españa"],
  "avatar": "",
  "sources": ["https://github.com/jdvivar/chiquito-ipsum-api (MIT)"],
  "preserve_case": true,
  "blocks": {"direct_map": 20, "wildcards": 3, "regex_rules": 4, "injectors": 12}
}
```

`origin` dice de dónde viene el personaje: `builtin` (de serie, dentro del binario),
`custom` (creado en la carpeta de personajes) o `modified` (de serie, sustituido por
una copia de la carpeta). `sources` y `tags` son siempre listas. `blocks.injectors` suma las tres listas
(`prefix`, `middle` y `suffix`). Si el personaje no existe: `404` con `not_found`.

### `GET /api/characters/{id}/package`

El JSON **exacto** del paquete en vigor, tal como está en su archivo (con su sangría
y sus saltos de línea), como `application/json`. La respuesta lleva una cabecera
`ETag` con la huella de ese contenido, que cambia cuando el contenido cambia:

```
ETag: "9f2b6c01d4a7e385"
```

Es lo que se carga para editar un personaje. No pide token. Si no existe, `404`
con `not_found`.

## Escritura y token

Comprobar y crear exigen la cabecera `Authorization: Bearer <token>`, con el token
de la variable de entorno `TRANSLATER_ADMIN_TOKEN` del servidor:

| Situación | Respuesta |
|---|---|
| El servidor no tiene token configurado (solo lectura) | `403` `read_only` |
| Falta la cabecera o el token no coincide | `401` `unauthorized`, con `WWW-Authenticate: Bearer` |
| Cuerpo con otro `Content-Type` que `application/json` | `415` `unsupported_media_type` |
| Cuerpo de más de 1 MiB | `413` `body_too_large` |

Listar, ver el detalle, traducir y la salud no piden token. `GET /api/health`
dice si la escritura está activa (`writes_enabled`) y si se puede crear
(`can_create`).

### `POST /api/characters/check`

El cuerpo es el JSON del personaje. Responde siempre `200`: un paquete inválido
no es un error de la petición, sino el resultado de la comprobación. No modifica
el catálogo ni el disco, y solo evalúa el formato: no mira si el `id` ya existe.

```json
{"valid": true}
```

```json
{"valid": false, "errors": [
  {"file": "entrada", "path": "meta.default_intensity", "message": "la intensidad debe estar entre 1 y 5 (hay 9)"},
  {"file": "entrada", "path": "regex_rules[0].pattern", "message": "regla \"rota\": patrón inválido: error parsing regexp: missing closing ): `(abc`"}
]}
```

Los errores salen todos juntos y en el orden de la validación. Un JSON mal
formado da un único error sin `path`.

### `POST /api/characters`

El cuerpo es el JSON del personaje. Si es válido se guarda como `<id>.json` en la
carpeta de personajes, se añade al catálogo y responde `201` con la misma ficha
que `GET /api/characters/{id}` y la cabecera `Location: /api/characters/<id>`.
El archivo contiene exactamente el JSON enviado. El personaje se puede consultar y
traducir de inmediato y sigue ahí tras reiniciar el servidor.

| Resultado | Respuesta |
|---|---|
| Paquete inválido | `422` `invalid_character`, con `details` igual que `errors` en `check` |
| El `id` ya existe (de serie, de la carpeta o añadido antes) | `409` `id_in_use` |
| El catálogo ya tiene el máximo de personajes | `409` `catalog_full` |
| El servidor no tiene carpeta de personajes | `403` `no_storage` |
| Fallo al escribir en disco | `500` `internal` (la causa queda en el registro) |

El `meta.id` solo admite minúsculas, dígitos y guiones, hasta 64 caracteres, así
que nunca puede salirse de la carpeta de personajes. Un archivo colocado a mano en
la carpeta no se ve hasta reiniciar, pero tampoco se sobrescribe: crear un
personaje con su mismo `id` responde `409`.

### `PUT /api/characters/{id}`

Sustituye el paquete de un personaje sin reiniciar el servidor. El cuerpo es el JSON
completo del personaje, con el mismo `meta.id` que la ruta: **el id no se puede
cambiar**. Responde `200` con la misma ficha que `GET /api/characters/{id}` y la
cabecera `ETag` del paquete nuevo. El archivo contiene exactamente el JSON enviado y
el cambio sigue ahí tras reiniciar.

Con un personaje de **serie** (los que van dentro del binario) el original no se
toca: se guarda una copia `<id>.json` en la carpeta de personajes que lo sustituye y
su `origin` pasa a `modified`. Un personaje `custom` se sobrescribe.

Si se envía `If-Match` con la huella (`ETag`) del paquete que se cargó para editar
(una o varias separadas por comas, o `*`), el cambio solo se aplica si sigue siendo
la actual; así no se pisa lo que otra persona haya guardado entre medias. Sin
`If-Match`, gana la última escritura.

| Resultado | Respuesta |
|---|---|
| Paquete inválido | `422` `invalid_character`, con `details` como en `check` |
| `meta.id` distinto del de la ruta | `422` `invalid_character`, con un detalle de ruta `meta.id` |
| No existe el personaje | `404` `not_found` |
| `If-Match` no coincide con la huella actual | `412` `precondition_failed` |
| El servidor no tiene carpeta de personajes | `403` `no_storage` |
| Fallo al escribir en disco | `500` `internal` (la causa queda en el registro) |

También vale para un personaje llamado `check`. Un fallo no cambia nada: ni el
catálogo ni el archivo anterior.

### `DELETE /api/characters/{id}/override`

Borra la copia de un personaje de serie que se modificó y lo devuelve a su versión
original, sin reiniciar. Responde `204` sin cuerpo: `chiquito.json` desaparece de la
carpeta y el `origin` vuelve a `builtin`. Las traducciones posteriores usan otra vez
el original.

| Resultado | Respuesta |
|---|---|
| No existe el personaje | `404` `not_found` |
| El personaje no tiene copia (es de serie sin modificar, o `custom`) | `409` `no_override` |
| Sin token / servidor en solo lectura / sin carpeta | `401` / `403` `read_only` / `403` `no_storage` |
| Fallo al borrar en disco | `500` `internal`; el personaje sigue modificado |

La copia se identifica por el `origin` que tiene el servidor en memoria, no por el
archivo: si alguien borró o cambió `<id>.json` a mano mientras el servidor estaba en
marcha, restaurar sigue funcionando (borrar un archivo que ya no está no es un error)
y el original vuelve; los cambios hechos a mano en la carpeta solo se ven al reiniciar.

## Documentación interactiva

El servidor publica su propio contrato y una página para probarlo, sin instalar nada:

- `GET /api/openapi.json`: el contrato **OpenAPI 3.0** de la API, con todas las rutas, sus
  cuerpos, respuestas (también los errores), ejemplos y el esquema de seguridad `Bearer`.
- `GET /api/docs`: la página de **Swagger UI**, que carga ese contrato. Ninguna de las dos
  pide token.

Para usarla:

1. Abre <http://127.0.0.1:8080/api/docs> (con `npm start` en `web/`, también en
   <http://localhost:4200/api/docs>: el proxy de desarrollo reenvía `/api`).
2. Las lecturas y la traducción se prueban directamente: despliega una operación, pulsa
   **Try it out** y **Execute**.
3. Para comprobar, crear, modificar o restaurar personajes, pulsa **Authorize**, escribe el
   token de escritura y confirma. Swagger UI lo envía como `Authorization: Bearer <token>`
   solo en las operaciones con candado, y no lo guarda: al recargar la página hay que
   volver a escribirlo.

Funciona **sin conexión a internet**: Swagger UI va dentro del binario (una copia sin
modificar de `swagger-ui-dist`, con su licencia Apache-2.0 y la versión anotada en
`api/swaggerui/NOTICE`) y la página no pide nada a otros servidores. Su respuesta lleva una
`Content-Security-Policy` que solo permite lo del propio origen; las demás respuestas de la
API no la llevan.

El contrato se escribe a mano en `api/openapi.json`. Un test comprueba que describe
exactamente las rutas del servidor y que las respuestas reales tienen los campos y los
tipos que declara, así que no puede quedarse atrás. Este documento sigue siendo la guía
para personas; el contrato, la referencia para programas.

## Traducir

### `POST /api/translate`

```json
{"character": "chiquito", "text": "Hola amigo", "intensity": 3, "seed": 1}
```

`character` y `text` son obligatorios. `intensity` (de 1 a 5) es opcional y, si no
se envía, se usa la del personaje. `seed` es opcional, un entero no negativo: con
la misma semilla el resultado es siempre el mismo; sin ella, cambia en cada llamada.
No hace falta token.

```json
{"character": "chiquito", "text": "Pecador pecador…", "intensity": 3, "seed": 1}
```

`intensity` es la efectiva (la del personaje si no se envió) y `seed` solo aparece
si se envió. El resultado es el mismo que da `cmd/translate` y el paquete
`translate` con esos parámetros.

| Resultado | Respuesta |
|---|---|
| El personaje no existe | `404` `not_found` |
| Falta `character` o `text`, hay campos desconocidos o un tipo incorrecto (por ejemplo, `seed` negativo o con decimales), o el JSON está mal formado | `400` `invalid_request` |
| `intensity` fuera de 1 a 5 | `400` `invalid_intensity` |
| El texto supera 50 000 bytes o contiene los caracteres reservados U+F0000 a U+FFFFD | `400` `invalid_text` |
| Una regla del personaje descarta texto protegido (una URL, un correo, un número…) | `422` `translation_failed`, con el nombre de la regla |
