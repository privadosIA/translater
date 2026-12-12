import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CopyButton } from './copy-button';

describe('CopyButton', () => {
  let fixture: ComponentFixture<CopyButton>;
  const el = () => fixture.nativeElement as HTMLElement;
  const button = () => el().querySelector('button') as HTMLButtonElement;
  const status = () => el().querySelector('[role="status"]')?.textContent?.trim() ?? '';

  /** Sustituye el portapapeles del navegador por uno simulado. */
  function clipboard(writeText: (t: string) => Promise<void>) {
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
  }

  async function show(text: string) {
    fixture.componentRef.setInput('text', text);
    await fixture.whenStable();
  }

  beforeEach(() => {
    fixture = TestBed.createComponent(CopyButton);
  });

  afterEach(() => {
    vi.useRealTimers();
    Reflect.deleteProperty(navigator, 'clipboard');
  });

  it('empieza como «Copiar» sin avisos', async () => {
    await show('hola');
    expect(button().textContent).toContain('Copiar');
    expect(status()).toBe('');
  });

  it('copia exactamente el texto y confirma «Copiado»', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    clipboard(writeText);
    const texto = 'Pecador <b>pecador</b>…\ncon salto y "comillas"';
    await show(texto);
    button().click();
    await fixture.whenStable();
    expect(writeText).toHaveBeenCalledExactlyOnceWith(texto);
    expect(button().textContent).toContain('Copiado');
    expect(status()).toBe('');
  });

  it('vuelve a «Copiar» pasados unos segundos', async () => {
    vi.useFakeTimers();
    clipboard(vi.fn().mockResolvedValue(undefined));
    await show('hola');
    button().click();
    await vi.advanceTimersByTimeAsync(10);
    await fixture.whenStable();
    expect(button().textContent).toContain('Copiado');
    await vi.advanceTimersByTimeAsync(2100);
    await fixture.whenStable();
    expect(button().textContent).toContain('Copiar');
    expect(button().textContent).not.toContain('Copiado');
  });

  it('si el navegador rechaza el acceso, explica que no se pudo copiar', async () => {
    clipboard(vi.fn().mockRejectedValue(new DOMException('denegado', 'NotAllowedError')));
    await show('hola');
    button().click();
    await fixture.whenStable();
    expect(status()).toContain('No se pudo copiar');
    expect(button().textContent).not.toContain('Copiado');
  });

  it('si el navegador no tiene portapapeles, también lo explica', async () => {
    await show('hola'); // sin navigator.clipboard
    button().click();
    await fixture.whenStable();
    expect(status()).toContain('No se pudo copiar');
  });

  it('el aviso de fallo desaparece solo y se puede reintentar con éxito', async () => {
    const writeText = vi.fn().mockRejectedValueOnce(new Error('no')).mockResolvedValue(undefined);
    clipboard(writeText);
    await show('hola');
    button().click();
    await fixture.whenStable();
    expect(status()).toContain('No se pudo copiar');
    button().click();
    await fixture.whenStable();
    expect(status()).toBe('');
    expect(button().textContent).toContain('Copiado');
  });

  it('el botón se anuncia con la etiqueta dada', async () => {
    fixture.componentRef.setInput('label', 'Copiar el resultado de Chiquito');
    await show('hola');
    expect(button().getAttribute('aria-label')).toBe('Copiar el resultado de Chiquito');
  });
});
