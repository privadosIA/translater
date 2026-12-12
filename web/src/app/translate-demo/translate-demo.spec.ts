import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CharacterSummary } from '../services/api.types';
import { EXAMPLES, TranslateDemo } from './translate-demo';

const summary = (id: string, name: string, intensity: number): CharacterSummary => ({
  id,
  name,
  description: 'd',
  default_intensity: intensity,
  tags: [],
  origin: 'builtin',
});

const CHARACTERS = [summary('chiquito', 'Chiquito', 3), summary('eugenio', 'Eugenio', 4), summary('klingon', 'Klingon', 2)];
const HEALTH = { status: 'ok', characters: 3, writes_enabled: true, can_create: true };
const errorBody = (code: string, message: string) => ({ error: { code, message } });

describe('TranslateDemo', () => {
  let fixture: ComponentFixture<TranslateDemo>;
  let http: HttpTestingController;
  const el = () => fixture.nativeElement as HTMLElement;
  const textarea = () => el().querySelector('textarea') as HTMLTextAreaElement;
  const select = () => el().querySelector('select') as HTMLSelectElement;
  const seedInput = () => el().querySelector('#demo-seed') as HTMLInputElement;
  const button = (text: string) =>
    Array.from(el().querySelectorAll('button')).find((b) => b.textContent?.includes(text)) as HTMLButtonElement;
  const translateBtn = () => el().querySelector('button[type="submit"]') as HTMLButtonElement;
  const checkedLevel = () => (el().querySelector('input[name="intensity"]:checked') as HTMLInputElement | null)?.value;
  const translateReqs = (): TestRequest[] => http.match('/api/translate');
  const resultText = () => el().querySelector('.result .text')?.textContent;

  beforeEach(() => {
    // Sin animaciones de entrada en las pruebas: movimiento reducido.
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('prefers-reduced-motion'), media: q }));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(TranslateDemo);
  });

  afterEach(() => {
    http.verify();
    vi.unstubAllGlobals();
  });

  /** Responde al catálogo y a la salud, y espera a que la página se pinte. */
  async function ready(list: CharacterSummary[] = CHARACTERS) {
    await fixture.whenStable();
    http.expectOne('/api/characters').flush({ characters: list });
    http.expectOne('/api/health').flush(HEALTH);
    await fixture.whenStable();
  }

  async function type(text: string) {
    textarea().value = text;
    textarea().dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  async function chooseCharacter(id: string) {
    select().value = id;
    select().dispatchEvent(new Event('change'));
    await fixture.whenStable();
  }

  async function chooseLevel(level: number) {
    const radio = el().querySelector(`input[name="intensity"][value="${level}"]`) as HTMLInputElement;
    radio.click();
    await fixture.whenStable();
  }

  async function setSeed(value: string) {
    seedInput().value = value;
    seedInput().dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  async function click(b: HTMLButtonElement) {
    b.click();
    await fixture.whenStable();
  }

  // --- 3.1 Carga del catálogo ------------------------------------------------------------

  describe('carga del catálogo', () => {
    it('mientras carga lo dice y «Traducir» está desactivado', async () => {
      await fixture.whenStable();
      expect(el().querySelector('[role="status"]')?.textContent).toContain('Cargando los personajes');
      expect(translateBtn().disabled).toBe(true);
      expect(el().querySelector('.blocker')?.textContent).toContain('cargando');
      http.expectOne('/api/characters');
      http.expectOne('/api/health');
    });

    it('con el catálogo cargado ofrece los personajes y elige el primero', async () => {
      await ready();
      expect(Array.from(select().options).map((o) => o.textContent?.trim())).toEqual(['Chiquito', 'Eugenio', 'Klingon']);
      expect(select().value).toBe('chiquito');
      expect(el().querySelector('[role="status"]')).toBeNull();
    });

    it('un catálogo vacío lo explica y ofrece añadir un personaje', async () => {
      await ready([]);
      expect(el().textContent).toContain('Todavía no hay ningún personaje');
      expect(el().querySelector('a[href="/anadir"]')?.textContent).toContain('Añadir un personaje');
      expect(el().querySelector('textarea')).toBeNull();
    });

    it('un error al cargar se muestra con una acción de reintentar', async () => {
      await fixture.whenStable();
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      http.expectOne('/api/health').flush(HEALTH);
      await fixture.whenStable();
      expect(el().querySelector('[role="alert"]')?.textContent).toContain('No se pudo conectar');
      expect(el().querySelector('textarea')).toBeNull();

      await click(button('Reintentar'));
      expect(el().querySelector('[role="alert"]')).toBeNull();
      http.expectOne('/api/characters').flush({ characters: CHARACTERS });
      http.expectOne('/api/health').flush(HEALTH);
      await fixture.whenStable();
      expect(el().querySelector('textarea')).not.toBeNull();
    });
  });

  // --- 3.1 Traducir un texto -----------------------------------------------------------------

  describe('traducir un texto', () => {
    beforeEach(() => ready());

    it('con semilla: la petición lleva exactamente los valores elegidos y se muestra lo que devuelve el servidor', async () => {
      await type('Hola amigo');
      await chooseCharacter('chiquito');
      await chooseLevel(3);
      await setSeed('1');
      await click(translateBtn());
      const [req] = translateReqs();
      expect(req.request.body).toEqual({ character: 'chiquito', text: 'Hola amigo', intensity: 3, seed: 1 });
      req.flush({ character: 'chiquito', text: 'Pecador pecador, amigo', intensity: 3, seed: 1 });
      await fixture.whenStable();
      expect(resultText()).toBe('Pecador pecador, amigo');
      expect(el().querySelector('.result .meta')?.textContent).toContain('Chiquito · intensidad 3 · semilla 1');
    });

    it('sin semilla la petición no lleva seed y el resultado no muestra ninguna', async () => {
      await type('Hola amigo');
      await click(translateBtn());
      const [req] = translateReqs();
      expect('seed' in req.request.body).toBe(false);
      req.flush({ character: 'chiquito', text: 'x', intensity: 3 });
      await fixture.whenStable();
      expect(el().querySelector('.result .meta')?.textContent).not.toContain('semilla');
    });

    it('mientras traduce, «Traducir» está desactivado y lo indica', async () => {
      await type('Hola');
      await click(translateBtn());
      expect(translateBtn().disabled).toBe(true);
      expect(translateBtn().textContent).toContain('Traduciendo');
      translateReqs()[0].flush({ character: 'chiquito', text: 'x', intensity: 3 });
      await fixture.whenStable();
      expect(translateBtn().disabled).toBe(false);
    });

    it('cambiar de personaje cambia la intensidad por defecto', async () => {
      expect(checkedLevel()).toBe('3');
      await chooseCharacter('klingon');
      expect(checkedLevel()).toBe('2');
      await chooseCharacter('eugenio');
      expect(checkedLevel()).toBe('4');
      expect(el().textContent).toContain('La del personaje');
    });

    it('una intensidad elegida a mano no la pisa un cambio de personaje, y se puede volver a la del personaje', async () => {
      await chooseLevel(5);
      await chooseCharacter('klingon');
      expect(checkedLevel()).toBe('5');
      await click(button('Usar la del personaje'));
      expect(checkedLevel()).toBe('2');
      expect(el().textContent).toContain('La del personaje');
    });

    it('Ctrl+Enter en el texto traduce igual que el botón', async () => {
      await type('Hola amigo');
      textarea().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }));
      await fixture.whenStable();
      const [req] = translateReqs();
      expect(req.request.body).toMatchObject({ character: 'chiquito', text: 'Hola amigo', intensity: 3 });
      req.flush({ character: 'chiquito', text: 'x', intensity: 3 });
    });

    it('Cmd+Enter también traduce y Enter solo no', async () => {
      await type('Hola');
      textarea().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      await fixture.whenStable();
      expect(translateReqs()).toHaveLength(0);
      textarea().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true }));
      await fixture.whenStable();
      expect(translateReqs()).toHaveLength(1);
    });

    it('Ctrl+Enter con el texto vacío no envía nada', async () => {
      textarea().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }));
      await fixture.whenStable();
      expect(translateReqs()).toHaveLength(0);
    });

    it('con el texto vacío «Traducir» está desactivado y se indica el motivo', async () => {
      expect(translateBtn().disabled).toBe(true);
      expect(el().querySelector('.blocker')?.textContent).toContain('Escribe un texto');
      await type('   ');
      expect(translateBtn().disabled).toBe(true);
      await type('Hola');
      expect(translateBtn().disabled).toBe(false);
      expect(el().querySelector('.blocker')).toBeNull();
    });

    it('con más de 50 000 bytes está desactivado, lo indica y marca el contador', async () => {
      await type('a'.repeat(50_001));
      expect(translateBtn().disabled).toBe(true);
      expect(el().querySelector('.blocker')?.textContent).toContain('50.000');
      expect(el().querySelector('.count')?.classList.contains('over')).toBe(true);
      await type('a'.repeat(50_000));
      expect(translateBtn().disabled).toBe(false);
      expect(el().querySelector('.count')?.classList.contains('over')).toBe(false);
    });

    it('el contador mide bytes, no caracteres', async () => {
      await type('ñ');
      expect(el().querySelector('.count')?.textContent).toContain('2 / 50.000 bytes');
    });

    it('una semilla inválida desactiva «Traducir» y lo explica', async () => {
      await type('Hola');
      await setSeed('abc');
      expect(translateBtn().disabled).toBe(true);
      expect(el().querySelector('.blocker')?.textContent).toContain('semilla');
    });

    it('una frase de ejemplo rellena el texto y se puede traducir sin escribir nada', async () => {
      await click(button('Frase 2'));
      expect(textarea().value).toBe(EXAMPLES[1]);
      expect(translateBtn().disabled).toBe(false);
      await click(translateBtn());
      expect(translateReqs()[0].request.body.text).toBe(EXAMPLES[1]);
    });
  });

  // --- 3.1 Errores de traducción ---------------------------------------------------------------

  describe('errores de traducción', () => {
    beforeEach(async () => {
      await ready();
      await type('Hola amigo');
    });

    it('un fallo de red informa de que no se pudo conectar y no muestra ningún resultado', async () => {
      await click(translateBtn());
      translateReqs()[0].error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(el().querySelector('.result [role="alert"]')?.textContent).toContain('No se pudo conectar con el servidor');
      expect(el().querySelector('.result .text')).toBeNull();
    });

    it('una regla que descarta texto muestra el motivo nombrando la regla', async () => {
      await click(translateBtn());
      translateReqs()[0].flush(errorBody('translation_failed', 'la regla «mayusculas» eliminó texto protegido'), { status: 422, statusText: 'x' });
      await fixture.whenStable();
      expect(el().querySelector('.result [role="alert"]')?.textContent).toContain('mayusculas');
    });

    it('un fallo después de una traducción correcta retira el resultado anterior', async () => {
      await click(translateBtn());
      translateReqs()[0].flush({ character: 'chiquito', text: 'resultado viejo', intensity: 3 });
      await fixture.whenStable();
      expect(resultText()).toBe('resultado viejo');

      await click(translateBtn());
      translateReqs()[0].flush(errorBody('invalid_text', 'el texto contiene un carácter reservado'), { status: 400, statusText: 'x' });
      await fixture.whenStable();
      expect(el().textContent).not.toContain('resultado viejo');
      expect(el().querySelector('.result [role="alert"]')?.textContent).toContain('carácter reservado');
    });

    it('un resultado correcto sustituye al error anterior', async () => {
      await click(translateBtn());
      translateReqs()[0].error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      await click(translateBtn());
      translateReqs()[0].flush({ character: 'chiquito', text: 'ya funciona', intensity: 3 });
      await fixture.whenStable();
      expect(el().querySelector('.result [role="alert"]')).toBeNull();
      expect(resultText()).toBe('ya funciona');
    });

    it('el resultado se pinta como texto, sin interpretar HTML', async () => {
      await click(translateBtn());
      const hostil = '<img src=x onerror="window.__pwned = true"><b>hola</b>';
      translateReqs()[0].flush({ character: 'chiquito', text: hostil, intensity: 3 });
      await fixture.whenStable();
      expect(resultText()).toBe(hostil);
      expect(el().querySelector('.result img, .result b')).toBeNull();
    });
  });

  // --- 3.2 Comparar intensidades ------------------------------------------------------------------

  describe('comparar intensidades', () => {
    beforeEach(async () => {
      await ready();
      await type('Hola amigo');
    });

    const cards = () => Array.from(el().querySelectorAll('app-compare-panel app-translation-card'));

    it('hace cinco peticiones con las intensidades 1 a 5 y la misma semilla, y muestra cinco resultados etiquetados', async () => {
      await setSeed('7');
      await click(button('Ver las 5 intensidades'));
      const reqs = translateReqs();
      expect(reqs.map((r) => r.request.body.intensity)).toEqual([1, 2, 3, 4, 5]);
      expect(new Set(reqs.map((r) => r.request.body.seed))).toEqual(new Set([7]));
      expect(new Set(reqs.map((r) => r.request.body.character))).toEqual(new Set(['chiquito']));
      reqs.forEach((r) => r.flush({ character: 'chiquito', text: `nivel ${r.request.body.intensity}`, intensity: r.request.body.intensity, seed: 7 }));
      await fixture.whenStable();
      expect(cards().map((c) => [c.querySelector('.label')?.textContent, c.querySelector('.text')?.textContent])).toEqual([
        ['Intensidad 1', 'nivel 1'],
        ['Intensidad 2', 'nivel 2'],
        ['Intensidad 3', 'nivel 3'],
        ['Intensidad 4', 'nivel 4'],
        ['Intensidad 5', 'nivel 5'],
      ]);
      expect(el().querySelector('app-compare-panel h2')?.textContent).toBe('Las 5 intensidades de Chiquito');
      expect(el().querySelector('app-compare-panel .seed')?.textContent).toContain('la que has fijado');
    });

    it('sin semilla las cinco comparten una elegida al azar, que se muestra', async () => {
      await click(button('Ver las 5 intensidades'));
      const reqs = translateReqs();
      const seeds = new Set(reqs.map((r) => r.request.body.seed));
      expect(seeds.size).toBe(1);
      const [seed] = [...seeds];
      expect(typeof seed).toBe('number');
      reqs.forEach((r) => r.flush({ character: 'chiquito', text: 'x', intensity: r.request.body.intensity, seed }));
      await fixture.whenStable();
      expect(el().querySelector('app-compare-panel .seed code')?.textContent).toBe(String(seed));
      expect(el().querySelector('app-compare-panel .seed')?.textContent).toContain('elegida al azar');
    });

    it('mientras se compara lo indica', async () => {
      await click(button('Ver las 5 intensidades'));
      expect(el().textContent).toContain('Traduciendo con las 5 intensidades');
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'x', intensity: 1 }));
      await fixture.whenStable();
      expect(el().textContent).not.toContain('Traduciendo con las 5 intensidades');
    });

    it('un resultado que falla muestra su error y las otras cuatro siguen', async () => {
      await click(button('Ver las 5 intensidades'));
      translateReqs().forEach((r) => {
        if (r.request.body.intensity === 4) r.flush(errorBody('translation_failed', 'regla rota'), { status: 422, statusText: 'x' });
        else r.flush({ character: 'chiquito', text: `ok ${r.request.body.intensity}`, intensity: r.request.body.intensity });
      });
      await fixture.whenStable();
      expect(cards()).toHaveLength(5);
      expect(cards()[3].querySelector('[role="alert"]')?.textContent).toContain('regla rota');
      expect(cards().filter((c) => c.querySelector('.text')).length).toBe(4);
    });

    it('una comparación nueva cancela la anterior', async () => {
      await click(button('Ver las 5 intensidades'));
      const first = translateReqs();
      expect(button('Ver las 5 intensidades').disabled).toBe(false);
      await click(button('Ver las 5 intensidades'));
      expect(first.every((r) => r.cancelled)).toBe(true);
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'segunda', intensity: r.request.body.intensity }));
      await fixture.whenStable();
      expect(cards()).toHaveLength(5);
    });

    it('una traducción única retira la comparación, y al revés', async () => {
      await click(button('Ver las 5 intensidades'));
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'c', intensity: r.request.body.intensity }));
      await fixture.whenStable();
      expect(el().querySelector('app-compare-panel')).not.toBeNull();

      await click(translateBtn());
      expect(el().querySelector('app-compare-panel')).toBeNull();
      translateReqs()[0].flush({ character: 'chiquito', text: 'única', intensity: 3 });
      await fixture.whenStable();
      expect(resultText()).toBe('única');

      await click(button('Ver las 5 intensidades'));
      expect(el().querySelector('.result')).toBeNull();
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'c', intensity: r.request.body.intensity }));
    });

    it('con el texto vacío los botones de comparar están desactivados', async () => {
      await type('');
      expect(button('Ver las 5 intensidades').disabled).toBe(true);
      expect(button('Probar con todos los personajes').disabled).toBe(true);
    });
  });

  // --- 3.2 Comparar personajes ------------------------------------------------------------------------

  describe('comparar personajes', () => {
    beforeEach(async () => {
      await ready();
      await type('Hola amigo');
    });

    it('hace una petición por personaje y muestra un resultado etiquetado con cada nombre', async () => {
      await chooseLevel(4);
      await setSeed('9');
      await click(button('Probar con todos los personajes'));
      const reqs = translateReqs();
      expect(reqs.map((r) => r.request.body.character)).toEqual(['chiquito', 'eugenio', 'klingon']);
      expect(new Set(reqs.map((r) => r.request.body.intensity))).toEqual(new Set([4]));
      expect(new Set(reqs.map((r) => r.request.body.seed))).toEqual(new Set([9]));
      reqs.forEach((r) => r.flush({ character: r.request.body.character, text: `dice ${r.request.body.character}`, intensity: 4, seed: 9 }));
      await fixture.whenStable();
      const cards = Array.from(el().querySelectorAll('app-compare-panel app-translation-card'));
      expect(cards.map((c) => [c.querySelector('.label')?.textContent, c.querySelector('.text')?.textContent])).toEqual([
        ['Chiquito', 'dice chiquito'],
        ['Eugenio', 'dice eugenio'],
        ['Klingon', 'dice klingon'],
      ]);
      expect(el().querySelector('app-compare-panel h2')?.textContent).toBe('Todos los personajes con intensidad 4');
    });

    it('un personaje que falla no tumba a los demás', async () => {
      await click(button('Probar con todos los personajes'));
      translateReqs().forEach((r) => {
        if (r.request.body.character === 'eugenio') r.error(new ProgressEvent('error'), { status: 0 });
        else r.flush({ character: r.request.body.character, text: 'ok', intensity: 3 });
      });
      await fixture.whenStable();
      const cards = Array.from(el().querySelectorAll('app-compare-panel app-translation-card'));
      expect(cards[1].querySelector('[role="alert"]')?.textContent).toContain('No se pudo conectar');
      expect(cards[0].querySelector('.text')?.textContent).toBe('ok');
      expect(cards[2].querySelector('.text')?.textContent).toBe('ok');
    });
  });

  // --- 3.3 Accesos para añadir y modificar ------------------------------------------------------------

  describe('accesos', () => {
    const link = (text: string) => Array.from(el().querySelectorAll('.shortcuts a')).find((a) => a.textContent?.includes(text)) as HTMLAnchorElement | undefined;

    it('con chiquito elegido hay un acceso a su edición y otro a su detalle', async () => {
      await ready();
      expect(link('Editar Chiquito')?.getAttribute('href')).toBe('/personajes/chiquito/editar');
      expect(link('Ver el detalle de Chiquito')?.getAttribute('href')).toBe('/personajes/chiquito');
    });

    it('los accesos siguen al personaje elegido', async () => {
      await ready();
      await chooseCharacter('klingon');
      expect(link('Editar Klingon')?.getAttribute('href')).toBe('/personajes/klingon/editar');
      expect(link('Ver el detalle de Klingon')?.getAttribute('href')).toBe('/personajes/klingon');
      expect(link('Editar Chiquito')).toBeUndefined();
    });

    it('hay un acceso a añadir un personaje', async () => {
      await ready();
      expect(link('Añadir un personaje')?.getAttribute('href')).toBe('/anadir');
    });

    it('la documentación de la API se abre en otra pestaña de forma segura', async () => {
      await ready();
      const docs = link('Documentación de la API')!;
      expect(docs.getAttribute('href')).toBe('/api/docs');
      expect(docs.getAttribute('target')).toBe('_blank');
      expect(docs.getAttribute('rel')).toBe('noopener noreferrer');
    });

    it('con el catálogo vacío no hay accesos a un personaje, pero sí a añadir y a la documentación', async () => {
      await ready([]);
      expect(link('Editar')).toBeUndefined();
      expect(link('Ver el detalle')).toBeUndefined();
      expect(link('Añadir un personaje')).toBeDefined();
      expect(link('Documentación de la API')).toBeDefined();
    });

    it('el resumen del servidor se ve junto a la demo y comparte la carga del catálogo', async () => {
      await ready();
      expect(el().querySelector('app-server-summary .total')?.textContent).toBe('3');
      expect(el().querySelector('app-server-summary .origins')?.textContent).toContain('3 de serie');
      http.expectNone('/api/characters'); // ni el resumen ni la demo piden el catálogo dos veces
    });

    it('si el servidor no responde, el resumen lo dice y se puede reintentar desde él', async () => {
      await fixture.whenStable();
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      http.expectOne('/api/health').error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(el().querySelector('app-server-summary [role="alert"]')?.textContent).toContain('no responde');
      await click(el().querySelector('app-server-summary [role="alert"] button') as HTMLButtonElement);
      http.expectOne('/api/characters').flush({ characters: CHARACTERS });
      http.expectOne('/api/health').flush(HEALTH);
      await fixture.whenStable();
      expect(el().querySelector('app-server-summary .total')?.textContent).toBe('3');
      expect(el().querySelector('textarea')).not.toBeNull();
    });
  });
});
