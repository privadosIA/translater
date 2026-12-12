# Formato del paquete de personaje (versión 1)

Un personaje es un archivo JSON. Para añadir uno basta con escribir el archivo y
dejarlo en la carpeta de personajes: no hay que tocar el código del motor.

Al cargarse, el paquete se valida entero. Si algo falla, el error indica el
archivo y el campo (`yoda.json: regex_rules[2].pattern: ...`) y se muestran
**todos** los problemas a la vez, no solo el primero.

## Ejemplo mínimo

Solo `schema_version` y `meta` son obligatorios. Los demás bloques, si faltan,
se tratan como vacíos.

```json
{
  "schema_version": 1,
  "meta": {
    "id": "yoda",
    "name": "Yoda",
    "description": "Habla con un orden de palabras peculiar.",
    "default_intensity": 3
  }
}
```

## Campos

Los campos desconocidos son un error: un `injector` en lugar de `injectors` no
se ignora en silencio, hace fallar la carga.

### `schema_version` (obligatorio)

Entero. Hoy solo existe la versión `1`; cualquier otra se rechaza.

### `meta` (obligatorio)

| Campo               | Tipo            | Regla                                           |
|---------------------|-----------------|-------------------------------------------------|
| `id`                | texto           | Obligatorio. Minúsculas, dígitos y guiones, hasta 64 caracteres. |
| `name`              | texto           | Obligatorio, no vacío.                          |
| `description`       | texto           | Obligatorio, no vacío.                          |
| `default_intensity` | entero          | Obligatorio, de 1 a 5.                          |
| `avatar`            | texto           | Opcional. URL o ruta.                           |
| `tags`              | lista de textos | Opcional.                                       |
| `sources`           | lista de textos | Opcional. URLs o notas de dónde sale el contenido; sin elementos vacíos. |
| `preserve_case`     | booleano        | Opcional, por defecto `true`. Con `true` el motor adapta las mayúsculas de cada reemplazo de `direct_map` a las del texto original (`Hola` → `Jarl`). Con `false` las deja exactamente como las escribes, para jergas donde la capitalización es significativa (en klingon, `Q` y `q` son sonidos distintos). |

El `id` es único en todo el catálogo: si dos archivos declaran el mismo, el
arranque falla nombrando ambos.

### `direct_map` (opcional)

Objeto que sustituye palabras o expresiones por otro texto. El valor puede ser un
texto o una lista de alternativas:

```json
"direct_map": {
  "hola": "jarl",
  "amigo": ["fistro", "pecador"],
  "no puedo": "no puedor"
}
```

- Las claves pueden tener varias palabras.
- Las claves son únicas **sin distinguir mayúsculas**: `Hola` y `hola` a la vez
  es un error, igual que repetir exactamente la misma clave.
- Una lista no puede estar vacía.

### `wildcards` (opcional)

Categorías de textos intercambiables. Cada clave es el nombre de la categoría
(minúsculas, dígitos, guiones y guiones bajos) y el valor, una lista no vacía:

```json
"wildcards": {
  "apelativo": ["fistro", "pecador", "jarl"]
}
```

Se usan escribiendo `{apelativo}` dentro de cualquier texto de `direct_map`, de
`regex_rules[].replace` o de `injectors`. Toda categoría referenciada tiene que
existir en `wildcards`.

**Llaves literales.** Para escribir una llave de verdad, duplícala: `{{` y `}}`.
Una llave suelta que no forme `{categoria}` ni esté duplicada es un error.

### `regex_rules` (opcional)

Lista de reglas de transformación por patrón:

```json
"regex_rules": [
  {
    "name": "pregunta-con-gancho",
    "pattern": "(?s)^(.*)\\?$",
    "replace": "${1}, {apelativo}?",
    "scope": "sentence",
    "probability": 0.5,
    "min_intensity": 2
  }
]
```

| Campo           | Obligatorio | Descripción                                                          |
|-----------------|-------------|----------------------------------------------------------------------|
| `name`          | sí          | Único dentro del paquete.                                            |
| `pattern`       | sí          | Expresión regular en sintaxis RE2. Se compila al cargar.             |
| `replace`       | sí          | Reemplazo. Admite `$1` y `${nombre}`. `""` borra lo encontrado.      |
| `scope`         | no          | `word`, `sentence` o `text`. Por defecto `word`.                     |
| `probability`   | no          | De 0 a 1. Por defecto `1`.                                           |
| `min_intensity` | no          | De 1 a 5: intensidad mínima para aplicar la regla. Por defecto `1`.  |

En el JSON las barras invertidas se escriben dobles: la expresión `\b` va como
`"\\b"`.

**Comodines dentro de `replace`.** `${nombre}` es una referencia a un grupo de
captura, no un comodín. Para un comodín usa `{categoria}` (sin `$` delante). Si
necesitas un `$` literal justo antes de un comodín, escribe `$$`: `"$${apelativo}"`
produce un dólar seguido de un comodín.

### `injectors` (opcional)

Textos de estilo que se insertan al principio (`prefix`), en medio (`middle`) o
al final (`suffix`) del texto. Cada lista puede faltar o estar vacía, pero sus
elementos no pueden ser cadenas vacías:

```json
"injectors": {
  "prefix": ["Mira, {apelativo},"],
  "suffix": ["¡Diodenoo!"]
}
```

## Limitaciones de RE2

Los patrones usan la sintaxis RE2 de Go, que es más limitada que PCRE o
JavaScript:

- **No hay lookahead ni lookbehind**: `(?=...)`, `(?!...)`, `(?<=...)` y
  `(?<!...)` fallan al cargar. Alternativa: captura lo que rodea con un grupo y
  devuélvelo en `replace` con `${1}`.
- **No hay referencias hacia atrás** (`\1` dentro del patrón).
- **`\b` y `\w` solo conocen ASCII.** Las letras con tilde o la `ñ` no cuentan
  como parte de una palabra, así que `\b` no funciona junto a ellas. Alternativa:
  para palabras con acentos, delimita con espacios o signos, por ejemplo
  `(^|\s)adiós(\s|$)`.
- Las banderas van dentro del patrón: `(?i)` ignora mayúsculas y `(?s)` hace que
  `.` incluya saltos de línea.
- Reordenar frases (por ejemplo, al estilo Yoda) es posible solo en casos
  sencillos: usa `scope: "sentence"` con grupos de captura. Si no basta, habrá
  que ampliar el formato en una versión nueva de `schema_version`.

## Dónde dejar el archivo

Los personajes de serie viven en `characters/` y se incluyen en el binario. Para
cargar otros desde una carpeta externa, coloca allí tus archivos `*.json` (solo
se leen los de la raíz de la carpeta, no los de subcarpetas).

## Modificar un personaje de serie

Un personaje de serie no se puede editar en su sitio (va dentro del binario), pero
se puede **sustituir**: un archivo de la carpeta externa con el mismo `meta.id` que
uno de serie gana al de serie, tanto en la CLI (`-dir`) como en el servidor. El
original no se toca: borrar ese archivo (o «Restaurar original» en la interfaz)
devuelve el personaje a su versión de serie. Lo que no se admite es repetir un `id`
dentro de la propia carpeta (dos archivos con el mismo `meta.id`): sigue siendo un
error.

