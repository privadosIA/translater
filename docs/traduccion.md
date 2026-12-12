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

## Inyectores de estilo

Es la última etapa: añade textos de `injectors.prefix`, `middle` y `suffix`. Cuántos
y dónde depende de la intensidad.

| Nivel | Se decide por | `prefix` | `suffix` | `middle` |
|---|---|---|---|---|
| 1 | texto entero; **como máximo un** inyector | 0,5 de insertar algo; el tipo (`prefix` o `suffix`) se elige al azar | | nunca |
| 2 | texto entero | 0,4 (a la primera frase) | 0,4 (a la última) | nunca |
| 3 | cada frase | 0,25 | 0,35 | hasta 1, con 0,3 |
| 4 | cada frase | 0,4 | 0,5 | hasta 1, con 0,6 |
| 5 | cada frase | 0,6 | 0,7 | hasta 2, con 0,6 cada uno |

El número esperado de inyectores por frase crece en cada nivel (0,5; 0,8; 0,9; 1,5
y 2,5 con las tres listas rellenas). Si una lista falta o está vacía, ese tipo no
se inserta nunca y su probabilidad **no** se reparte entre los demás.

### Dónde va cada uno

- **`prefix`** va al principio de la frase. Si no termina en `.`, `!`, `?` o `…`,
  la inicial del texto original pasa a minúscula (`Mira, fistro, quiero pan.`),
  salvo con `preserve_case: false` o si es una sigla. Si cierra frase
  (`¡Diodenoo!`), la inicial se conserva (`¡Diodenoo! Quiero pan.`).
- **`suffix`** va al final de la frase. Si no termina en signo de cierre, entra
  **antes** de la puntuación final (`Quiero pan, fistro.`); si lo tiene, va
  **después**, separado por un espacio (`Quiero pan. ¡Diodenoo!`).
- **`middle`** va entre dos palabras de la misma frase separadas solo por
  espacios: nunca al principio ni al final, nunca tras una coma ni dentro de una
  expresión sustituida o de una URL, un correo o un número. Una frase de una sola
  palabra no lleva `middle`.

Los textos de los inyectores admiten comodines (`{apelativo}`) y llaves literales
(`{{`, `}}`), igual que `direct_map`.
