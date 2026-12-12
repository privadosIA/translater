import { ComponentFixture, TestBed } from '@angular/core/testing';
import { TranslationCard } from './translation-card';

describe('TranslationCard', () => {
  let fixture: ComponentFixture<TranslationCard>;
  const el = () => fixture.nativeElement as HTMLElement;

  async function show(inputs: Record<string, unknown>) {
    for (const [k, v] of Object.entries(inputs)) fixture.componentRef.setInput(k, v);
    await fixture.whenStable();
  }

  beforeEach(() => {
    fixture = TestBed.createComponent(TranslationCard);
  });

  it('muestra la etiqueta, el texto y el botón de copiar', async () => {
    await show({ label: 'Chiquito', text: 'Pecador pecador', meta: 'Intensidad 3 · semilla 1' });
    expect(el().querySelector('.label')?.textContent).toBe('Chiquito');
    expect(el().querySelector('.text')?.textContent).toBe('Pecador pecador');
    expect(el().querySelector('.meta')?.textContent).toBe('Intensidad 3 · semilla 1');
    expect(el().querySelector('app-copy-button button')?.getAttribute('aria-label')).toBe('Copiar el resultado de Chiquito');
  });

  it('pinta el texto como texto, sin interpretar HTML', async () => {
    const hostil = '<img src=x onerror="window.__pwned = true"><script>window.__pwned = true</script><b>negrita</b>';
    await show({ label: 'Resultado', text: hostil });
    expect(el().querySelector('.text')?.textContent).toBe(hostil);
    expect(el().querySelector('img, script, b')).toBeNull();
    expect((window as unknown as { __pwned?: boolean }).__pwned).toBeUndefined();
  });

  it('respeta los saltos de línea del texto', async () => {
    await show({ label: 'Resultado', text: 'uno\ndos' });
    expect(getComputedStyle(el().querySelector('.text')!).whiteSpace).toBe('pre-wrap');
  });

  it('sin datos secundarios no muestra el hueco', async () => {
    await show({ label: 'Resultado', text: 'x' });
    expect(el().querySelector('.meta')).toBeNull();
  });

  it('un fallo muestra el motivo y ni texto ni botón de copiar', async () => {
    await show({ label: 'Eugenio', text: 'residuo', error: 'No se pudo conectar con el servidor.' });
    expect(el().querySelector('[role="alert"]')?.textContent).toBe('No se pudo conectar con el servidor.');
    expect(el().querySelector('.text')).toBeNull();
    expect(el().querySelector('app-copy-button')).toBeNull();
    expect(el().querySelector('.card')?.classList.contains('failed')).toBe(true);
  });
});
