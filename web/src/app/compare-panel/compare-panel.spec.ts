import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CompareRow } from '../services/demo.service';
import { ComparePanel } from './compare-panel';

const ok = (key: string, label: string, text: string): CompareRow => ({ key, label, status: 'ok', text, intensity: 3 });
const failed = (key: string, label: string, message: string): CompareRow => ({ key, label, status: 'error', message });

describe('ComparePanel', () => {
  let fixture: ComponentFixture<ComparePanel>;
  const el = () => fixture.nativeElement as HTMLElement;
  const cards = () => Array.from(el().querySelectorAll('app-translation-card'));

  async function show(rows: CompareRow[], extra: Record<string, unknown> = {}) {
    fixture.componentRef.setInput('title', 'Las 5 intensidades');
    fixture.componentRef.setInput('rows', rows);
    fixture.componentRef.setInput('seed', 7);
    for (const [k, v] of Object.entries(extra)) fixture.componentRef.setInput(k, v);
    await fixture.whenStable();
  }

  beforeEach(() => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('prefers-reduced-motion'), media: q }));
    fixture = TestBed.createComponent(ComparePanel);
  });

  afterEach(() => vi.unstubAllGlobals());

  it('muestra un resultado etiquetado por fila, en orden', async () => {
    await show([ok('1', 'Intensidad 1', 'uno'), ok('2', 'Intensidad 2', 'dos'), ok('3', 'Intensidad 3', 'tres')]);
    expect(el().querySelector('h2')?.textContent).toBe('Las 5 intensidades');
    expect(cards().map((c) => [c.querySelector('.label')?.textContent, c.querySelector('.text')?.textContent])).toEqual([
      ['Intensidad 1', 'uno'],
      ['Intensidad 2', 'dos'],
      ['Intensidad 3', 'tres'],
    ]);
  });

  it('indica la semilla compartida y si es la fijada o una elegida al azar', async () => {
    await show([ok('1', 'a', 'x')], { random: true });
    expect(el().querySelector('.seed code')?.textContent).toBe('7');
    expect(el().querySelector('.seed')?.textContent).toContain('elegida al azar');

    fixture.componentRef.setInput('random', false);
    await fixture.whenStable();
    expect(el().querySelector('.seed')?.textContent).toContain('la que has fijado');
    expect(el().querySelector('.seed')?.textContent).not.toContain('al azar');
  });

  it('un error en una fila no afecta a las demás', async () => {
    await show([ok('1', 'Intensidad 1', 'uno'), failed('2', 'Intensidad 2', 'una regla eliminó el texto'), ok('3', 'Intensidad 3', 'tres')]);
    const c = cards();
    expect(c[0].querySelector('.text')?.textContent).toBe('uno');
    expect(c[1].querySelector('[role="alert"]')?.textContent).toContain('una regla eliminó el texto');
    expect(c[1].querySelector('.text')).toBeNull();
    expect(c[2].querySelector('.text')?.textContent).toBe('tres');
    expect(el().querySelector('.partial')?.textContent).toContain('Una traducción ha fallado');
  });

  it('con varios fallos los cuenta', async () => {
    await show([failed('1', 'a', 'x'), failed('2', 'b', 'y'), ok('3', 'c', 'z')]);
    expect(el().querySelector('.partial')?.textContent).toContain('2 traducciones han fallado');
  });

  it('sin fallos no muestra el aviso', async () => {
    await show([ok('1', 'a', 'x')]);
    expect(el().querySelector('.partial')).toBeNull();
  });

  it('pinta los textos sin interpretar HTML', async () => {
    await show([ok('1', 'a', '<script>window.__pwned = true</script><i>hola</i>')]);
    expect(el().querySelector('script, i')).toBeNull();
    expect(el().querySelector('.text')?.textContent).toBe('<script>window.__pwned = true</script><i>hola</i>');
  });

  it('con movimiento reducido no anima la entrada de los resultados', async () => {
    await show([ok('1', 'a', 'x'), ok('2', 'b', 'y')]);
    for (const item of Array.from(el().querySelectorAll<HTMLElement>('.item'))) {
      expect(item.style.opacity).toBe('');
      expect(item.style.transform).toBe('');
    }
  });

  it('actualiza las filas cuando llega una comparación nueva', async () => {
    await show([ok('1', 'a', 'viejo')]);
    fixture.componentRef.setInput('rows', [ok('1', 'a', 'nuevo'), ok('2', 'b', 'otro')]);
    await fixture.whenStable();
    expect(cards().map((c) => c.querySelector('.text')?.textContent)).toEqual(['nuevo', 'otro']);
  });
});
