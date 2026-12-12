# Traducción de textos con un personaje

El paquete `translate` aplica un personaje (ver [formato-personaje.md](formato-personaje.md))
a un texto. Es un motor genérico: lo que cambia de un personaje a otro está en su
JSON, no en el código.

## Uso

```go
cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
if err != nil { /* ... */ }

chiquito, _ := cat.Get("chiquito")
tr, err := translate.New(chiquito)
if err != nil { /* ... */ }

seed := uint64(1)
out, err := tr.Translate("Hola amigo", translate.Options{Intensity: 3, Seed: &seed})
```

`New` se llama una vez por personaje; el `Translator` resultante no cambia y se
puede usar desde varias goroutines a la vez.

## Opciones

| Opción | Significado |
|---|---|
| `Intensity` | De 1 a 5. Con 0 se usa `meta.default_intensity` del personaje. Cualquier otro valor fuera de 1 a 5 devuelve `ErrIntensity`. |
| `Seed` | Fija el azar. Con la misma semilla, el mismo personaje, texto e intensidad dan siempre el mismo resultado. Si es `nil`, el azar es distinto en cada llamada. |

## Qué no se toca

Las URL (`http://`, `https://`, `www.`), las direcciones de correo y los números
salen exactamente como entraron. Los saltos de línea CRLF y CR se convierten en LF.
El texto no puede contener los caracteres U+F0000 a U+FFFFD, que el motor usa
internamente (`ErrReservedRune`).

Los textos con tildes deben estar normalizados en NFC: la biblioteca estándar de
Go no incluye normalización Unicode y una `é` escrita como `e` + acento combinado
no coincide con las claves del paquete.

## Reemplazo léxico (`direct_map`)

Cada palabra o expresión del texto que coincida con una clave se sustituye por una
de sus alternativas (si hay varias, se elige una al azar con la semilla).

- **Palabra completa**: la clave `amigo` no coincide dentro de `amigos`.
- **Sin distinguir mayúsculas, pero con tildes**: `HOLA` coincide con `hola`;
  `adios` no coincide con `adiós`.
- **La clave más larga gana**: con las claves `no` y `no puedo`, el texto
  `no puedo ir` usa la segunda.
- **Expresiones de varias palabras**: las palabras deben ir separadas solo por
  espacios o tabuladores. Un salto de línea o un signo de puntuación en medio
  impide la coincidencia. Una clave con guion (`anti-ciclón`) exige ese guion.
- **Una clave debe empezar y acabar en una palabra**: `¡hola!` no es una clave
  válida para el motor.
- Las palabras se reconocen con reglas Unicode, así que `mañana` o `adiós`
  funcionan aunque `\b` de las expresiones regulares (solo ASCII) no las vea.
- Lo que sustituye el diccionario no se vuelve a sustituir (`a → b` y `b → c`
  convierten `a b` en `b c`) ni lo reprocesan después las reglas de ámbito `word`.

### Mayúsculas del reemplazo

Con `meta.preserve_case` en `true` (por defecto), el reemplazo copia el patrón de
mayúsculas del texto original:

| Original | Reemplazo `jarl` |
|---|---|
| `HOLA` (todo en mayúsculas, dos o más letras) | `JARL` |
| `Hola` (inicial en mayúscula) | `Jarl` |
| `hola` u otro patrón (`hOLA`) | `jarl` |

Con `preserve_case: false` el reemplazo sale exactamente como está en el paquete.
Esta adaptación solo se aplica a `direct_map`; el resultado de una regla regex lo
decide su patrón.

## Reglas regex (`regex_rules`)

Tras el reemplazo léxico, las reglas se aplican **en el orden del paquete** y cada
una trabaja sobre el resultado de la anterior.

- **Umbral**: una regla se omite si la intensidad es menor que su `min_intensity`.
- **Probabilidad**: se sortea por cada coincidencia, no por regla. Con `0` nunca
  se aplica y con `1` siempre (sin gastar azar).
- **Ámbito** (`scope`): decide sobre qué trozo se evalúa el patrón.
  - `word`: cada palabra por separado. El patrón no puede cruzar palabras, así que
    un patrón con espacios nunca coincide; para eso usa `sentence` o `text`.
  - `sentence`: cada frase. Una frase acaba en una racha de `.`, `!`, `?` o `…`
    seguida de espacio o fin de texto, o en un salto de línea. Una abreviatura
    como `Sr.` corta la frase.
  - `text`: el texto entero, de una sola vez. Con `^` y `$` el patrón coincide una vez.
- **Reemplazo**: `$1`, `${1}` y `${nombre}` son grupos de captura y `$$` un dólar
  literal. Ojo: `$1ello` se lee como el grupo llamado `1ello`; escribe `${1}ello`.
  `{categoria}` es un comodín (se elige un elemento al azar) y `{{` y `}}` son llaves
  literales. Un `$` dentro de un elemento de `wildcards` es texto, no un grupo.
- **Lo ya sustituido no se reprocesa**: las reglas `word` nunca ven lo que produjo
  `direct_map`. Las reglas `sentence` y `text` lo ven como un carácter opaco que
  deben conservar.

### Patrones que descartan texto

Un patrón voraz como `^.*$` sustituye toda la frase y, con ella, las URL, los
correos, los números y lo traducido por el diccionario. Si una regla hace
desaparecer alguno de ellos, la traducción **falla** con un error que nombra la
regla (`ErrRuleDroppedText`) en lugar de perder texto en silencio. Para conservar
el texto, captúralo y devuélvelo: `^(.*)$` con `${1}!`.
