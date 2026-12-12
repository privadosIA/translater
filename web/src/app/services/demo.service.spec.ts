import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { CharacterSummary } from './api.types';
import { DemoService, MAX_TEXT_BYTES } from './demo.service';

const summary = (id: string, name: string, intensity: number, origin: CharacterSummary['origin'] = 'builtin'): CharacterSummary => ({
  id,
  name,
  description: 'd',
  default_intensity: intensity,
  tags: [],
  origin,
});

const CHARACTERS = [summary('klingon', 'Klingon', 2), summary('chiquito', 'Chiquito', 3), summary('eugenio', 'Eugenio', 4)];
const HEALTH = { status: 'ok', characters: 3, writes_enabled: true, can_create: true };
const errorBody = (code: string, message: string) => ({ error: { code, message } });

describe('DemoService', () => {
  let demo: DemoService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [DemoService, provideHttpClient(), provideHttpClientTesting()] });
    demo = TestBed.inject(DemoService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  const translateReqs = (): TestRequest[] => http.match('/api/translate');

  function loaded(list = CHARACTERS) {
    demo.load();
    http.expectOne('/api/characters').flush({ characters: list });
    http.expectOne('/api/health').flush(HEALTH);
  }

  describe('catálogo', () => {
    it('empieza cargando y no deja traducir', () => {
      demo.load();
      expect(demo.catalog()).toEqual({ kind: 'loading' });
      expect(demo.blocker()).toContain('cargando');
      expect(demo.canTranslate()).toBe(false);
      http.expectOne('/api/characters');
      http.expectOne('/api/health');
    });

    it('ordena por id y elige el primer personaje', () => {
      loaded();
      expect(demo.characters().map((c) => c.id)).toEqual(['chiquito', 'eugenio', 'klingon']);
      expect(demo.characterId()).toBe('chiquito');
      expect(demo.health()).toEqual({ kind: 'ready', health: HEALTH });
    });

    it('un catálogo vacío no elige a nadie', () => {
      loaded([]);
      expect(demo.catalog()).toEqual({ kind: 'ready', characters: [] });
      expect(demo.characterId()).toBeNull();
      expect(demo.blocker()).toContain('Elige un personaje');
    });

    it('un fallo del listado se guarda con su mensaje y se puede reintentar', () => {
      demo.load();
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      http.expectOne('/api/health').flush(HEALTH);
      expect(demo.catalog()).toEqual({ kind: 'error', message: expect.stringContaining('No se pudo conectar') });

      demo.load();
      expect(demo.catalog()).toEqual({ kind: 'loading' });
      http.expectOne('/api/characters').flush({ characters: CHARACTERS });
      http.expectOne('/api/health').flush(HEALTH);
      expect(demo.catalog().kind).toBe('ready');
    });

    it('un fallo de la salud se guarda aparte', () => {
      demo.load();
      http.expectOne('/api/characters').flush({ characters: CHARACTERS });
      http.expectOne('/api/health').error(new ProgressEvent('error'), { status: 0 });
      expect(demo.catalog().kind).toBe('ready');
      expect(demo.health().kind).toBe('error');
    });

    it('conserva el personaje elegido al recargar si sigue existiendo', () => {
      loaded();
      demo.chooseCharacter('eugenio');
      loaded();
      expect(demo.characterId()).toBe('eugenio');
    });
  });

  describe('intensidad', () => {
    beforeEach(() => loaded());

    it('por defecto es la del personaje, y cambia al cambiar de personaje', () => {
      expect(demo.intensity()).toBe(3); // chiquito
      demo.chooseCharacter('klingon');
      expect(demo.intensity()).toBe(2);
      demo.chooseCharacter('eugenio');
      expect(demo.intensity()).toBe(4);
    });

    it('una intensidad elegida a mano no la pisa un cambio de personaje', () => {
      demo.chooseIntensity(5);
      expect(demo.intensity()).toBe(5);
      demo.chooseCharacter('klingon');
      expect(demo.intensity()).toBe(5);
    });

    it('elegir «la del personaje» vuelve a la intensidad por defecto', () => {
      demo.chooseIntensity(5);
      demo.chooseIntensity(null);
      expect(demo.intensity()).toBe(3);
    });
  });

  describe('semilla', () => {
    it.each([
      ['', { kind: 'none' }],
      ['  ', { kind: 'none' }],
      ['0', { kind: 'ok', value: 0 }],
      ['42', { kind: 'ok', value: 42 }],
      [' 7 ', { kind: 'ok', value: 7 }],
      ['-1', { kind: 'invalid' }],
      ['1.5', { kind: 'invalid' }],
      ['abc', { kind: 'invalid' }],
      ['9007199254740993', { kind: 'invalid' }],
    ])('«%s» es %o', (text, expected) => {
      demo.setSeed(text);
      expect(demo.seed()).toEqual(expected);
    });

    it('una semilla inválida impide traducir y lo explica', () => {
      loaded();
      demo.setText('Hola');
      demo.setSeed('abc');
      expect(demo.canTranslate()).toBe(false);
      expect(demo.blocker()).toContain('semilla');
    });
  });

  describe('texto', () => {
    beforeEach(() => loaded());

    it('vacío o solo espacios no se puede traducir', () => {
      expect(demo.canTranslate()).toBe(false);
      demo.setText('   \n ');
      expect(demo.canTranslate()).toBe(false);
      expect(demo.blocker()).toContain('Escribe un texto');
    });

    it('el límite se mide en bytes UTF-8, no en caracteres', () => {
      demo.setText('a'.repeat(MAX_TEXT_BYTES));
      expect(demo.canTranslate()).toBe(true);
      demo.setText('a'.repeat(MAX_TEXT_BYTES + 1));
      expect(demo.canTranslate()).toBe(false);
      expect(demo.blocker()).toContain('50.000');
      // 25 001 caracteres de 2 bytes superan el límite aunque sean menos de 50 000 caracteres.
      demo.setText('ñ'.repeat(25_001));
      expect(demo.textBytes()).toBe(50_002);
      expect(demo.canTranslate()).toBe(false);
    });
  });

  describe('traducir', () => {
    beforeEach(() => {
      loaded();
      demo.setText('Hola amigo');
    });

    it('la petición lleva exactamente los valores elegidos', () => {
      demo.chooseIntensity(3);
      demo.setSeed('1');
      demo.translate();
      expect(demo.single()).toEqual({ kind: 'loading' });
      expect(demo.canTranslate()).toBe(false);
      const [req] = translateReqs();
      expect(req.request.body).toEqual({ character: 'chiquito', text: 'Hola amigo', intensity: 3, seed: 1 });
      const result = { character: 'chiquito', text: 'Pecador…', intensity: 3, seed: 1 };
      req.flush(result);
      expect(demo.single()).toEqual({ kind: 'done', result });
      expect(demo.canTranslate()).toBe(true);
    });

    it('sin semilla no envía seed y el resultado no la trae', () => {
      demo.translate();
      const [req] = translateReqs();
      expect('seed' in req.request.body).toBe(false);
      expect(req.request.body.intensity).toBe(3);
      req.flush({ character: 'chiquito', text: 'x', intensity: 3 });
      const s = demo.single();
      expect(s.kind === 'done' && s.result.seed).toBeUndefined();
    });

    it('con la semilla 0 sí la envía', () => {
      demo.setSeed('0');
      demo.translate();
      expect(translateReqs()[0].request.body.seed).toBe(0);
    });

    it('no hace nada si no se puede traducir', () => {
      demo.setText('');
      demo.translate();
      expect(translateReqs()).toHaveLength(0);
      expect(demo.single()).toEqual({ kind: 'idle' });
    });

    it('un fallo retira el resultado anterior y muestra solo el error', () => {
      demo.translate();
      translateReqs()[0].flush({ character: 'chiquito', text: 'bien', intensity: 3 });
      expect(demo.single().kind).toBe('done');

      demo.translate();
      expect(demo.single()).toEqual({ kind: 'loading' }); // el anterior ya no se ve
      translateReqs()[0].error(new ProgressEvent('error'), { status: 0 });
      expect(demo.single()).toEqual({ kind: 'error', message: expect.stringContaining('No se pudo conectar') });
    });

    it('una regla que descarta texto se explica con el motivo del servidor', () => {
      demo.translate();
      translateReqs()[0].flush(errorBody('translation_failed', 'la regla «mayusculas» eliminó texto protegido'), { status: 422, statusText: 'x' });
      expect(demo.single()).toEqual({ kind: 'error', message: expect.stringContaining('mayusculas') });
    });

    it('mientras traduce no se puede lanzar otra traducción', () => {
      demo.translate();
      const first = translateReqs()[0];
      expect(demo.canTranslate()).toBe(false);
      demo.translate();
      expect(translateReqs()).toHaveLength(0);
      first.flush({ character: 'chiquito', text: 'primera', intensity: 3 });
      expect(demo.canTranslate()).toBe(true);
    });

    it('una traducción única retira la comparación anterior', () => {
      demo.compareIntensities();
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'c', intensity: r.request.body.intensity }));
      expect(demo.comparison()).not.toBeNull();
      demo.translate();
      expect(demo.comparison()).toBeNull();
      translateReqs()[0].flush({ character: 'chiquito', text: 'única', intensity: 3 });
    });

    it('una comparación cancela la traducción en curso', () => {
      demo.translate();
      const single = translateReqs()[0];
      demo.compareIntensities();
      expect(single.cancelled).toBe(true);
      expect(demo.single()).toEqual({ kind: 'idle' });
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'c', intensity: r.request.body.intensity }));
      expect(demo.comparison()?.rows).toHaveLength(5);
    });
  });

  describe('comparar intensidades', () => {
    beforeEach(() => {
      loaded();
      demo.setText('Hola amigo');
    });

    it('hace cinco peticiones, intensidades 1 a 5, con la misma semilla fijada', () => {
      demo.setSeed('7');
      demo.compareIntensities();
      expect(demo.comparing()).toBe('intensities');
      const reqs = translateReqs();
      expect(reqs.map((r) => r.request.body.intensity)).toEqual([1, 2, 3, 4, 5]);
      expect(new Set(reqs.map((r) => r.request.body.seed))).toEqual(new Set([7]));
      expect(new Set(reqs.map((r) => r.request.body.character))).toEqual(new Set(['chiquito']));
      reqs.forEach((r) => r.flush({ character: 'chiquito', text: `t${r.request.body.intensity}`, intensity: r.request.body.intensity, seed: 7 }));
      const c = demo.comparison()!;
      expect(c).toMatchObject({ kind: 'intensities', title: 'Las 5 intensidades de Chiquito', seed: 7, random: false });
      expect(c.rows.map((r) => r.label)).toEqual(['Intensidad 1', 'Intensidad 2', 'Intensidad 3', 'Intensidad 4', 'Intensidad 5']);
      expect(demo.comparing()).toBeNull();
    });

    it('sin semilla, las cinco comparten una elegida al azar que se guarda', () => {
      demo.compareIntensities();
      const reqs = translateReqs();
      const seeds = new Set(reqs.map((r) => r.request.body.seed));
      expect(seeds.size).toBe(1);
      const [seed] = [...seeds];
      expect(Number.isInteger(seed) && seed >= 0 && seed < 2 ** 31).toBe(true);
      reqs.forEach((r) => r.flush({ character: 'chiquito', text: 'x', intensity: r.request.body.intensity, seed }));
      expect(demo.comparison()).toMatchObject({ seed, random: true });
    });

    it('un fallo se queda en su fila y las otras cuatro siguen', () => {
      demo.compareIntensities();
      const reqs = translateReqs();
      reqs.forEach((r) => {
        if (r.request.body.intensity === 3) r.flush(errorBody('translation_failed', 'regla x'), { status: 422, statusText: 'x' });
        else r.flush({ character: 'chiquito', text: 'ok', intensity: r.request.body.intensity });
      });
      const rows = demo.comparison()!.rows;
      expect(rows.map((r) => r.status)).toEqual(['ok', 'ok', 'error', 'ok', 'ok']);
      expect(rows[2]).toMatchObject({ status: 'error', message: expect.stringContaining('regla x') });
    });

    it('una comparación nueva cancela la anterior', () => {
      demo.compareIntensities();
      const first = translateReqs();
      expect(demo.canCompare()).toBe(true); // se puede relanzar sin esperar
      demo.compareIntensities();
      expect(first.every((r) => r.cancelled)).toBe(true);
      expect(demo.comparison()).toBeNull();
      translateReqs().forEach((r) => r.flush({ character: 'chiquito', text: 'ok', intensity: r.request.body.intensity }));
      expect(demo.comparison()?.rows).toHaveLength(5);
    });
  });

  describe('comparar personajes', () => {
    beforeEach(() => {
      loaded();
      demo.setText('Hola amigo');
    });

    it('hace una petición por personaje con la intensidad y la semilla elegidas', () => {
      demo.chooseIntensity(4);
      demo.setSeed('9');
      demo.compareCharacters();
      const reqs = translateReqs();
      expect(reqs.map((r) => r.request.body.character)).toEqual(['chiquito', 'eugenio', 'klingon']);
      expect(new Set(reqs.map((r) => r.request.body.intensity))).toEqual(new Set([4]));
      expect(new Set(reqs.map((r) => r.request.body.seed))).toEqual(new Set([9]));
      reqs.forEach((r) => r.flush({ character: r.request.body.character, text: `de ${r.request.body.character}`, intensity: 4, seed: 9 }));
      const c = demo.comparison()!;
      expect(c).toMatchObject({ kind: 'characters', title: 'Todos los personajes con intensidad 4', seed: 9, random: false });
      expect(c.rows.map((r) => r.label)).toEqual(['Chiquito', 'Eugenio', 'Klingon']);
    });

    it('un fallo de un personaje no tumba a los demás', () => {
      demo.compareCharacters();
      translateReqs().forEach((r) => {
        if (r.request.body.character === 'eugenio') r.error(new ProgressEvent('error'), { status: 0 });
        else r.flush({ character: r.request.body.character, text: 'ok', intensity: 3 });
      });
      expect(demo.comparison()!.rows.map((r) => r.status)).toEqual(['ok', 'error', 'ok']);
    });
  });

  it('no deja nada pendiente al destruirse', () => {
    loaded();
    demo.setText('Hola');
    demo.translate();
    const [req] = translateReqs();
    TestBed.resetTestingModule();
    expect(req.cancelled).toBe(true);
  });
});
