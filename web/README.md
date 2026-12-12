# Interfaz web

Interfaz Angular para **probar** el traductor y **comprobar**, **añadir** y **modificar** sus personajes. Habla
con la API HTTP del servidor Go (ver [docs/api.md](../docs/api.md)) y no copia
ninguna regla de validación: la fuente única es el paquete Go `character`.

## Pantallas

| Ruta | Qué hay |
|---|---|
| `/` | **Inicio (demo)**: escribe un texto, elige un personaje, la intensidad (1 a 5) y una semilla opcional, y pulsa «Traducir» (o `Ctrl+Enter`). También «Ver las 5 intensidades» y «Probar con todos los personajes», con la misma semilla para que la comparación sea justa (si no fijas ninguna, se elige una al azar y se muestra para poder repetirla). Al lado, el resumen del servidor y los accesos a editar, añadir y la documentación de la API. |
| `/personajes` | Listado de personajes, con su origen. |
| `/personajes/:id` | Detalle, con «Editar» y «Restaurar original». |
| `/personajes/:id/editar` | Edición del JSON de un personaje. |
| `/comprobar` | Comprobar un JSON sin guardarlo. |
| `/anadir` | Añadir un personaje. |

Traducir, comparar y el resumen no piden token.

## Requisitos

Node.js y npm. Desde esta carpeta:

```sh
npm install
```

## Scripts

| Comando | Qué hace |
|---|---|
| `npm start` | Servidor de desarrollo en http://localhost:4200. Reenvía `/api` al servidor Go en `127.0.0.1:8080` (`proxy.conf.json`), así que arráncalo antes. |
| `npm run build` | Compila la aplicación en `dist/web`. |
| `npm test` | Tests de componentes y servicios (Vitest). Añade `-- --watch=false` para una sola pasada. |
| `npm run check:conventions` | Comprueba las convenciones de abajo. Debe pasar siempre. |
| `npm run test:conventions` | Tests del propio comprobador de convenciones. |

## Convenciones

Son las del propietario del proyecto y las hace cumplir `npm run check:conventions`:

- **SCSS** para los estilos, un `.scss` por componente. Sin CSS plano ni Tailwind.
- **Plantillas en archivo aparte** (`templateUrl`) y estilos en archivo aparte (`styleUrl`): nunca dentro de la clase.
- **Una carpeta por componente**, con su `.ts`, `.html`, `.scss` y `.spec.ts`.
- **`src/app/shared/`** para los componentes comunes (usados por más de uno) y **`src/app/services/`** para los servicios.
- La hoja global (`src/styles.scss`) respeta `prefers-reduced-motion`.

```
src/app/
  translate-demo/  character-list/  character-detail/  character-edit/   # una carpeta por componente
  character-check/ character-add/   compare-panel/     server-summary/
  demo-shortcuts/  token-field/     not-found/
  shared/          error-list/  json-editor/  source-link/  auto-animate/ # lo común
                   copy-button/  translation-card/  origin-badge/  motion/
  services/        character-api.service.ts  demo.service.ts  draft.service.ts  # servicios
src/styles.scss    # tokens de diseño (variables CSS) y reglas base
src/styles/        # mixins SCSS compartidos
```

Si un componente que no está en `shared/` acaba usándose desde dos carpetas, el
comprobador avisa para que valores moverlo.

## Diseño y movimiento

Todo el aspecto sale de los tokens de `src/styles.scss` (paleta tintada con acento
ámbar, tema claro y oscuro, tipografía Plus Jakarta Sans y Geist autoalojadas). Las
reglas de movimiento son estas:

- `appAutoAnimate` (`src/app/shared/auto-animate/`) en las listas dinámicas y en los
  contenedores con `@if` / `@for`, para transiciones suaves del DOM.
- `motion` con física de muelle (`spring`) o la curva `cubic-bezier(0.16, 1, 0.3, 1)`;
  nunca animaciones lineales ni el antiguo `@angular/animations`.
- Microinteracciones táctiles en todo botón y tarjeta interactivos: elevación al pasar
  el ratón, hundimiento al pulsar y sombra suave (mixin `interactive` en
  `src/styles/_mixins.scss`).
- Se respeta siempre `prefers-reduced-motion`: la hoja global anula transiciones y
  animaciones, y las utilidades de `motion` no animan si el usuario lo pide.

## Probarla con la API real

```sh
# En la raíz del repositorio: el servidor Go, con un token para poder comprobar y añadir
mkdir -p mis-personajes
TRANSLATER_ADMIN_TOKEN=un-token-de-16-o-mas-caracteres go run ./cmd/api -dir ./mis-personajes

# En web/: la interfaz
npm start
```

Abre http://localhost:4200. La demo, el listado y el detalle no piden token; para **Comprobar**,
**Añadir**, **Editar** y **Restaurar original** escribe el mismo token en el campo «Token de escritura» de la cabecera. Sin
token, o si el servidor no lo tiene configurado, la interfaz explica qué falta.

En el detalle de un personaje, **Editar** abre su JSON exacto, que se comprueba y se
guarda enviando la huella (`If-Match`) con la que se abrió: si otra persona lo guardó
antes, la interfaz avisa y ofrece cargar la versión actual o guardar de todos modos.
Un personaje de serie no se reescribe: se guarda una copia en la carpeta que lo
sustituye (etiqueta «Modificado») y **Restaurar original**, con confirmación dentro de
la página, la borra.
