#!/usr/bin/env node
// Comprueba las convenciones del front end (spec frontend-conventions):
//
//   - cada componente vive en su propia carpeta, con su .ts, .html, .scss y .spec.ts;
//   - las plantillas y los estilos son archivos aparte (templateUrl / styleUrl), nunca
//     escritos dentro de la clase, y los estilos son SCSS, nunca CSS plano;
//   - los componentes viven en src/app/<nombre>/ o, si son comunes, en
//     src/app/shared/<nombre>/, y los servicios en src/app/services/;
//   - la hoja global respeta prefers-reduced-motion.
//
// Un componente que no está en shared/ pero se importa desde dos o más carpetas
// produce un aviso (no falla): ser común es una decisión de revisión.
//
// Uso: node scripts/check-conventions.mjs [--root <carpeta del proyecto web>]

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { basename, dirname, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const IGNORED = new Set(['node_modules', 'dist', '.angular', '.git', 'coverage']);
const FORBIDDEN_STYLE_EXT = ['.css', '.sass', '.less'];

/** Devuelve todos los archivos de dir (rutas absolutas), sin entrar en carpetas ignoradas. */
function walk(dir) {
  const out = [];
  if (!existsSync(dir)) return out;
  for (const name of readdirSync(dir)) {
    if (IGNORED.has(name)) continue;
    const full = join(dir, name);
    if (statSync(full).isDirectory()) out.push(...walk(full));
    else out.push(full);
  }
  return out;
}

/** Texto del objeto literal de @Component({ ... }), contando llaves y saltando cadenas. */
function decoratorBody(src) {
  const at = src.search(/@Component\s*\(/);
  if (at < 0) return null;
  const open = src.indexOf('{', at);
  if (open < 0) return '';
  let depth = 0;
  let quote = null;
  for (let i = open; i < src.length; i++) {
    const c = src[i];
    if (quote) {
      if (c === '\\') i++;
      else if (c === quote) quote = null;
      continue;
    }
    if (c === '"' || c === "'" || c === '`') quote = c;
    else if (c === '{') depth++;
    else if (c === '}' && --depth === 0) return src.slice(open + 1, i);
  }
  return src.slice(open + 1);
}

function stringsIn(text) {
  return [...text.matchAll(/['"`]([^'"`]+)['"`]/g)].map((m) => m[1]);
}

/**
 * Comprueba el proyecto web en root y devuelve { errors, warnings }, listas de
 * mensajes que empiezan por la ruta del archivo afectado.
 */
export function check(root) {
  const errors = [];
  const warnings = [];
  const appDir = join(root, 'src', 'app');
  const rel = (p) => relative(root, p).split(sep).join('/');
  const files = walk(appDir);

  // Hojas de estilo que no son SCSS.
  for (const f of files) {
    if (FORBIDDEN_STYLE_EXT.some((e) => f.endsWith(e))) {
      errors.push(`${rel(f)}: las hojas de estilo deben ser SCSS, no ${f.slice(f.lastIndexOf('.'))}`);
    }
  }

  const tsFiles = files.filter((f) => f.endsWith('.ts') && !f.endsWith('.spec.ts') && !f.endsWith('.d.ts'));
  const components = [];

  for (const file of tsFiles) {
    const src = readFileSync(file, 'utf8');

    if (/@Injectable\s*\(/.test(src) && !rel(file).startsWith('src/app/services/')) {
      const name = src.match(/export\s+class\s+(\w+)/)?.[1] ?? basename(file);
      errors.push(`${rel(file)}: el servicio ${name} debe estar en src/app/services/`);
    }

    const body = decoratorBody(src);
    if (body === null) continue;

    const name = src.match(/export\s+class\s+(\w+)/)?.[1] ?? basename(file, '.ts');
    const dir = dirname(file);
    const base = basename(file, '.ts');
    components.push({ file, name, dir });
    const where = `${rel(file)}: componente ${name}`;

    // Estructura de carpetas: src/app/<x>/<x>.ts, src/app/shared/<x>/<x>.ts o la raíz src/app/app.ts.
    const parts = relative(appDir, file).split(sep);
    const isRoot = parts.length === 1 && parts[0] === 'app.ts';
    const isFeature = parts.length === 2 && parts[0] !== 'shared' && parts[0] !== 'services';
    const isShared = parts.length === 3 && parts[0] === 'shared';
    if (!isRoot && !isFeature && !isShared) {
      errors.push(`${where}: debe estar en su propia carpeta, src/app/<nombre>/ o src/app/shared/<nombre>/`);
    }

    // Plantilla: archivo aparte.
    if (/(^|[\s,{])template\s*:/.test(body)) {
      errors.push(`${where}: la plantilla está escrita dentro de la clase (template:); usa templateUrl con un .html`);
    }
    const templateUrl = body.match(/templateUrl\s*:\s*['"`]([^'"`]+)['"`]/)?.[1];
    if (!templateUrl && !/(^|[\s,{])template\s*:/.test(body)) {
      errors.push(`${where}: no tiene plantilla; usa templateUrl con un .html`);
    }
    if (templateUrl) {
      if (!templateUrl.endsWith('.html')) errors.push(`${where}: templateUrl debe apuntar a un .html (${templateUrl})`);
      else if (!existsSync(resolve(dir, templateUrl))) errors.push(`${where}: falta la plantilla ${templateUrl}`);
    } else if (!existsSync(join(dir, `${base}.html`))) {
      errors.push(`${where}: falta ${base}.html en su carpeta`);
    }

    // Estilos: archivo SCSS aparte.
    if (/(^|[\s,{])styles?\s*:/.test(body)) {
      errors.push(`${where}: los estilos están escritos dentro de la clase (styles:); usa styleUrl con un .scss`);
    }
    const styleMatch = body.match(/styleUrls?\s*:\s*(\[[^\]]*\]|['"`][^'"`]+['"`])/);
    const styleUrls = styleMatch ? stringsIn(styleMatch[1]) : [];
    if (styleUrls.length === 0) {
      errors.push(`${where}: no tiene hoja de estilos; usa styleUrl con un .scss`);
    }
    for (const u of styleUrls) {
      if (!u.endsWith('.scss')) errors.push(`${where}: styleUrl debe apuntar a un .scss (${u})`);
      else if (!existsSync(resolve(dir, u))) errors.push(`${where}: falta la hoja de estilos ${u}`);
    }
    if (styleUrls.length === 0 && !existsSync(join(dir, `${base}.scss`))) {
      errors.push(`${where}: falta ${base}.scss en su carpeta`);
    }

    // Tests junto al componente.
    if (!existsSync(join(dir, `${base}.spec.ts`))) {
      errors.push(`${where}: falta ${base}.spec.ts en su carpeta`);
    }
  }

  // Un solo componente por carpeta.
  const byDir = new Map();
  for (const c of components) byDir.set(c.dir, [...(byDir.get(c.dir) ?? []), c]);
  for (const [dir, list] of byDir) {
    if (list.length > 1 && relative(appDir, dir) !== '') {
      const names = list.map((c) => c.name).join(', ');
      errors.push(`${rel(dir)}/: tiene ${list.length} componentes (${names}); cada componente va en su propia carpeta`);
    }
  }

  // Aviso: un componente que no está en shared/ y lo importan dos o más carpetas.
  const importers = new Map(); // archivo del componente -> carpetas que lo importan
  const componentFiles = new Set(components.map((c) => c.file));
  for (const file of tsFiles) {
    const src = readFileSync(file, 'utf8');
    for (const m of src.matchAll(/from\s+['"](\.[^'"]+)['"]/g)) {
      const target = resolve(dirname(file), m[1]) + '.ts';
      if (!componentFiles.has(target) || dirname(target) === dirname(file)) continue;
      importers.set(target, new Set([...(importers.get(target) ?? []), dirname(file)]));
    }
  }
  for (const c of components) {
    const users = importers.get(c.file);
    const inShared = relative(appDir, c.file).split(sep)[0] === 'shared';
    if (users && users.size >= 2 && !inShared) {
      warnings.push(`${rel(c.file)}: el componente ${c.name} lo importan ${users.size} carpetas; valora moverlo a src/app/shared/`);
    }
  }

  // Movimiento reducido en la hoja global.
  const globalStyles = join(root, 'src', 'styles.scss');
  if (!existsSync(globalStyles)) {
    errors.push('src/styles.scss: falta la hoja global');
  } else if (!/@media\s*\(\s*prefers-reduced-motion\s*:\s*reduce\s*\)/.test(readFileSync(globalStyles, 'utf8'))) {
    errors.push('src/styles.scss: falta la regla @media (prefers-reduced-motion: reduce)');
  }

  return { errors, warnings };
}

function main(argv) {
  const rootArg = argv.indexOf('--root');
  const root =
    rootArg >= 0 && argv[rootArg + 1]
      ? resolve(argv[rootArg + 1])
      : resolve(dirname(fileURLToPath(import.meta.url)), '..');

  const { errors, warnings } = check(root);
  for (const w of warnings) console.warn(`aviso: ${w}`);
  for (const e of errors) console.error(`error: ${e}`);
  if (errors.length > 0) {
    console.error(`\n${errors.length} incumplimiento(s) de las convenciones.`);
    return 1;
  }
  console.log(`Convenciones correctas${warnings.length ? ` (${warnings.length} aviso(s))` : ''}.`);
  return 0;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  process.exit(main(process.argv.slice(2)));
}
