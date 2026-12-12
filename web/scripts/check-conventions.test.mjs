// Tests de check-conventions.mjs con árboles de ejemplo: uno válido y uno por cada
// infracción. Se ejecutan con `npm run test:conventions`.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { after, describe, it } from 'node:test';
import { fileURLToPath } from 'node:url';

import { check } from './check-conventions.mjs';

const SCRIPT = join(dirname(fileURLToPath(import.meta.url)), 'check-conventions.mjs');
const made = [];
after(() => made.forEach((d) => rmSync(d, { recursive: true, force: true })));

const GLOBAL_OK = '@media (prefers-reduced-motion: reduce) { * { animation: none; } }\n';

/** Crea un proyecto en un directorio temporal con los archivos indicados (ruta -> contenido). */
function project(files, { globalStyles = GLOBAL_OK } = {}) {
  const root = mkdtempSync(join(tmpdir(), 'conv-'));
  made.push(root);
  const all = { 'src/styles.scss': globalStyles, ...files };
  for (const [path, content] of Object.entries(all)) {
    if (content === null) continue;
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), content);
  }
  return root;
}

const cls = (name) => name.split('-').map((p) => p[0].toUpperCase() + p.slice(1)).join('');

/** Archivos de un componente completo en dir (con sus cuatro archivos). */
function component(dir, name, { decorator, omit = [], extra = '' } = {}) {
  const decorated =
    decorator ??
    `{ selector: 'app-${name}', templateUrl: './${name}.html', styleUrl: './${name}.scss' }`;
  const files = {
    [`${dir}/${name}.ts`]: `import { Component } from '@angular/core';\n${extra}\n@Component(${decorated})\nexport class ${cls(name)} {}\n`,
    [`${dir}/${name}.html`]: '<p>hola</p>\n',
    [`${dir}/${name}.scss`]: ':host { display: block; }\n',
    [`${dir}/${name}.spec.ts`]: "describe('x', () => { it('y', () => {}); });\n",
  };
  for (const f of omit) files[`${dir}/${name}.${f}`] = null;
  return files;
}

const valid = () => ({
  ...component('src/app', 'app'),
  ...component('src/app/character-list', 'character-list'),
  ...component('src/app/shared/error-list', 'error-list'),
  'src/app/services/character-api.service.ts': "import { Injectable } from '@angular/core';\n@Injectable({ providedIn: 'root' })\nexport class CharacterApiService {}\n",
});

describe('árbol válido', () => {
  it('no tiene errores ni avisos', () => {
    const { errors, warnings } = check(project(valid()));
    assert.deepEqual(errors, []);
    assert.deepEqual(warnings, []);
  });

  it('admite varios archivos de estilo SCSS y un componente compartido', () => {
    const files = {
      ...valid(),
      ...component('src/app/shared/json-editor', 'json-editor', {
        decorator: "{ selector: 'app-json-editor', templateUrl: './json-editor.html', styleUrls: ['./json-editor.scss'] }",
      }),
    };
    assert.deepEqual(check(project(files)).errors, []);
  });
});

describe('infracciones de un componente', () => {
  const failing = (name, files, expected, opts) =>
    it(name, () => {
      const { errors } = check(project(files, opts));
      assert.ok(errors.length > 0, 'debería haber errores');
      for (const frag of expected) {
        assert.ok(errors.some((e) => e.includes(frag)), `ningún error contiene «${frag}»:\n${errors.join('\n')}`);
      }
    });

  failing(
    'falta la plantilla .html',
    { ...valid(), ...component('src/app/character-detail', 'character-detail', { omit: ['html'] }) },
    ['CharacterDetail', 'character-detail.html'],
  );
  failing(
    'falta la hoja .scss',
    { ...valid(), ...component('src/app/character-detail', 'character-detail', { omit: ['scss'] }) },
    ['CharacterDetail', 'character-detail.scss'],
  );
  failing(
    'falta el archivo de tests',
    { ...valid(), ...component('src/app/character-detail', 'character-detail', { omit: ['spec.ts'] }) },
    ['CharacterDetail', 'character-detail.spec.ts'],
  );
  failing(
    'plantilla escrita dentro de la clase',
    {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail', {
        decorator: "{ selector: 'app-x', template: '<p>hola</p>', styleUrl: './character-detail.scss' }",
      }),
    },
    ['CharacterDetail', 'template:'],
  );
  failing(
    'plantilla con comillas invertidas dentro de la clase',
    {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail', {
        decorator: "{ selector: 'app-x', template: `<p>hola</p>`, styleUrl: './character-detail.scss' }",
      }),
    },
    ['CharacterDetail', 'template:'],
  );
  failing(
    'estilos escritos dentro de la clase',
    {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail', {
        decorator: "{ selector: 'app-x', templateUrl: './character-detail.html', styles: [':host { color: red }'] }",
      }),
    },
    ['CharacterDetail', 'styles:'],
  );
  failing(
    'hoja de estilos en CSS plano',
    {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail', {
        decorator: "{ selector: 'app-x', templateUrl: './character-detail.html', styleUrl: './character-detail.css' }",
      }),
      'src/app/character-detail/character-detail.css': ':host { color: red }\n',
    },
    ['CharacterDetail', '.scss', 'character-detail.css'],
  );
  failing(
    'componente sin hoja de estilos',
    {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail', {
        decorator: "{ selector: 'app-x', templateUrl: './character-detail.html' }",
        omit: ['scss'],
      }),
    },
    ['CharacterDetail', 'hoja de estilos'],
  );
  failing(
    'componente suelto en src/app',
    { ...valid(), ...component('src/app', 'character-detail') },
    ['CharacterDetail', 'su propia carpeta'],
  );
  failing(
    'componente en una carpeta demasiado profunda que no es shared',
    { ...valid(), ...component('src/app/pages/character-detail', 'character-detail') },
    ['CharacterDetail', 'su propia carpeta'],
  );
  failing(
    'dos componentes en la misma carpeta',
    {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail'),
      ...component('src/app/character-detail', 'extra-card'),
    },
    ['src/app/character-detail/', 'CharacterDetail', 'ExtraCard'],
  );
  failing(
    'servicio fuera de services/',
    {
      ...valid(),
      'src/app/character-list/api.ts': "@Injectable({ providedIn: 'root' })\nexport class ApiThing {}\n",
    },
    ['ApiThing', 'src/app/services/'],
  );
  failing(
    'una hoja CSS suelta en la app',
    { ...valid(), 'src/app/shared/error-list/otra.css': 'a { color: red }\n' },
    ['otra.css', 'SCSS'],
  );
  failing('falta la regla de movimiento reducido', valid(), ['prefers-reduced-motion'], { globalStyles: 'body { margin: 0 }\n' });
});

describe('aviso de componente compartido', () => {
  it('avisa sin fallar cuando dos carpetas importan un componente que no está en shared/', () => {
    const files = {
      ...valid(),
      ...component('src/app/source-link', 'source-link'),
      ...component('src/app/character-detail', 'character-detail', { extra: "import { SourceLink } from '../source-link/source-link';" }),
      ...component('src/app/character-check', 'character-check', { extra: "import { SourceLink } from '../source-link/source-link';" }),
    };
    const { errors, warnings } = check(project(files));
    assert.deepEqual(errors, []);
    assert.equal(warnings.length, 1);
    assert.match(warnings[0], /SourceLink/);
    assert.match(warnings[0], /shared/);
  });

  it('no avisa si el componente ya está en shared/', () => {
    const files = {
      ...valid(),
      ...component('src/app/character-detail', 'character-detail', { extra: "import { ErrorList } from '../shared/error-list/error-list';" }),
      ...component('src/app/character-check', 'character-check', { extra: "import { ErrorList } from '../shared/error-list/error-list';" }),
    };
    assert.deepEqual(check(project(files)).warnings, []);
  });
});

describe('línea de comandos', () => {
  const run = (root) => spawnSync(process.execPath, [SCRIPT, '--root', root], { encoding: 'utf8' });

  it('termina bien con un árbol válido', () => {
    const r = run(project(valid()));
    assert.equal(r.status, 0, r.stderr);
    assert.match(r.stdout, /correctas/);
  });

  it('termina con error y nombra el componente cuando hay una infracción', () => {
    const r = run(project({ ...valid(), ...component('src/app/character-detail', 'character-detail', { omit: ['html'] }) }));
    assert.equal(r.status, 1);
    assert.match(r.stderr, /CharacterDetail/);
    assert.match(r.stderr, /character-detail\.html/);
  });
});
