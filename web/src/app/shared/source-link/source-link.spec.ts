import { ComponentFixture, TestBed } from '@angular/core/testing';
import { SourceLink } from './source-link';

describe('SourceLink', () => {
  let fixture: ComponentFixture<SourceLink>;
  const el = () => fixture.nativeElement as HTMLElement;

  async function show(source: string) {
    fixture.componentRef.setInput('source', source);
    await fixture.whenStable();
  }

  beforeEach(() => {
    fixture = TestBed.createComponent(SourceLink);
  });

  it('una URL https es un enlace seguro que abre en otra pestaña', async () => {
    await show('https://github.com/jdvivar/chiquito-ipsum-api');
    const a = el().querySelector('a')!;
    expect(a.getAttribute('href')).toBe('https://github.com/jdvivar/chiquito-ipsum-api');
    expect(a.getAttribute('rel')).toBe('noopener noreferrer');
    expect(a.getAttribute('target')).toBe('_blank');
    expect(a.textContent).toBe('https://github.com/jdvivar/chiquito-ipsum-api');
  });

  it('una URL http también es un enlace', async () => {
    await show('http://klingonska.org/dict/');
    expect(el().querySelector('a')?.getAttribute('href')).toBe('http://klingonska.org/dict/');
  });

  it('el esquema se reconoce sin distinguir mayúsculas', async () => {
    await show('HTTPS://Example.org/x');
    expect(el().querySelector('a')).not.toBeNull();
  });

  it('una nota se muestra como texto', async () => {
    await show('Contenido propio de ejemplo');
    expect(el().querySelector('a')).toBeNull();
    expect(el().querySelector('.note')?.textContent).toBe('Contenido propio de ejemplo');
  });

  it.each([
    'javascript:alert(1)',
    'JaVaScRiPt:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'ftp://example.org/x',
    'file:///etc/passwd',
    'vbscript:msgbox(1)',
    '//example.org/x',
    'https://',
    'example.org',
  ])('«%s» se muestra como texto y no como enlace', async (source) => {
    await show(source);
    expect(el().querySelector('a')).toBeNull();
    expect(el().textContent).toContain(source);
  });

  it('una nota que menciona una URL no es un enlace', async () => {
    await show('Contrastado con https://github.com/x/y (MIT)');
    expect(el().querySelector('a')).toBeNull();
  });

  it('una URL con espacios alrededor sigue siendo un enlace', async () => {
    await show('  https://example.org  ');
    expect(el().querySelector('a')?.getAttribute('href')).toBe('https://example.org/');
  });

  it('el contenido se pinta como texto, nunca como HTML', async () => {
    await show('<b onmouseover=alert(1)>negrita</b>');
    expect(el().querySelector('b')).toBeNull();
    expect(el().textContent).toContain('<b');
  });
});
