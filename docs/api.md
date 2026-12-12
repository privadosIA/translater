# API HTTP

Todas las rutas cuelgan de `/api`. Las peticiones y respuestas son JSON
(`application/json; charset=utf-8`). Las lecturas y la traducción no necesitan
token; comprobar y crear un personaje sí (ver [Escritura y token](#escritura-y-token)).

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
| `POST /api/characters/check` | token | Comprueba un JSON de personaje sin guardarlo. |
| `POST /api/characters` | token | Crea un personaje. |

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
  {"id": "chiquito", "name": "Chiquito", "description": "…", "default_intensity": 3, "tags": ["humor", "españa"]}
]}
```

### `GET /api/characters/{id}`

```json
{
  "id": "chiquito", "name": "Chiquito", "description": "…", "default_intensity": 3,
  "tags": ["humor", "españa"],
  "avatar": "",
  "sources": ["https://github.com/jdvivar/chiquito-ipsum-api (MIT)"],
  "preserve_case": true,
  "blocks": {"direct_map": 20, "wildcards": 3, "regex_rules": 4, "injectors": 12}
}
```

`sources` y `tags` son siempre listas. `blocks.injectors` suma las tres listas
(`prefix`, `middle` y `suffix`). Si el personaje no existe: `404` con `not_found`.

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
