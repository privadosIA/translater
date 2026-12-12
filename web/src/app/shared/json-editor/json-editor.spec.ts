import { ComponentFixture, TestBed } from '@angular/core/testing';
import { JsonEditor, MAX_FILE_BYTES, MINIMAL_TEMPLATE, fileProblem } from './json-editor';

describe('JsonEditor', () => {
  let fixture: ComponentFixture<JsonEditor>;
  const el = () => fixture.nativeElement as HTMLElement;
  const textarea = () => el().querySelector('textarea') as HTMLTextAreaElement;
  const fileInput = () => el().querySelector('input[type="file"]') as HTMLInputElement;
  const notice = () => el().querySelector('[role="alert"]')?.textContent?.trim() ?? null;

  /** Simula elegir un archivo en el selector. */
  async function pick(file: File) {
    Object.defineProperty(fileInput(), 'files', { value: [file], configurable: true });
    fileInput().dispatchEvent(new Event('change'));
    await fixture.whenStable();
    // La lectura del archivo es asíncrona: se espera a que termine.
    await new Promise((r) => setTimeout(r, 20));
    await fixture.whenStable();
  }

  beforeEach(async () => {
    fixture = TestBed.createComponent(JsonEditor);
    await fixture.whenStable();
  });

  describe('sin plantilla', () => {
    it('con template=false no ofrece «Usar plantilla» pero sí subir un archivo', async () => {
      fixture.componentRef.setInput('template', false);
      await fixture.whenStable();
      const buttons = Array.from(el().querySelectorAll('button')).map((b) => b.textContent);
      expect(buttons.some((t) => t?.includes('plantilla'))).toBe(false);
      expect(el().textContent).toContain('Subir archivo');
    });

    it('por defecto sí la ofrece', () => {
      expect(Array.from(el().querySelectorAll('button')).some((b) => b.textContent?.includes('plantilla'))).toBe(true);
    });
  });

  describe('plantilla de partida', () => {
    it('el botón rellena el editor con un paquete mínimo', async () => {
      (Array.from(el().querySelectorAll('button')).find((b) => b.textContent?.includes('plantilla')) as HTMLButtonElement).click();
      await fixture.whenStable();
      expect(fixture.componentInstance.value()).toBe(MINIMAL_TEMPLATE);
      expect(textarea().value).toBe(MINIMAL_TEMPLATE);
    });

    it('la plantilla es un paquete mínimo con la forma que pide la API', () => {
      const pack = JSON.parse(MINIMAL_TEMPLATE);
      expect(pack.schema_version).toBe(1);
      expect(Object.keys(pack).sort()).toEqual(['meta', 'schema_version']);
      expect(pack.meta.id).toMatch(/^[a-z0-9-]{1,64}$/);
      expect(pack.meta.name.trim()).not.toBe('');
      expect(pack.meta.description.trim()).not.toBe('');
      expect(pack.meta.default_intensity).toBeGreaterThanOrEqual(1);
      expect(pack.meta.default_intensity).toBeLessThanOrEqual(5);
    });
  });

  describe('escribir', () => {
    it('lo que se escribe es el valor, y viceversa', async () => {
      textarea().value = '{"a": 1}';
      textarea().dispatchEvent(new Event('input'));
      expect(fixture.componentInstance.value()).toBe('{"a": 1}');

      fixture.componentRef.setInput('value', '{"b": 2}');
      await fixture.whenStable();
      expect(textarea().value).toBe('{"b": 2}');
    });

    it('la etiqueta está asociada al área de texto', () => {
      const label = el().querySelector('label.label') as HTMLLabelElement;
      expect(label.htmlFor).toBe(textarea().id);
      expect(label.textContent).toContain('JSON del personaje');
    });
  });

  describe('subir un archivo', () => {
    it('acepta solo .json', () => {
      expect(fileInput().accept).toBe('.json,application/json');
    });

    it('un .json de tamaño permitido aparece en el editor y se puede editar', async () => {
      await pick(new File(['{"schema_version": 1}'], 'yoda.json', { type: 'application/json' }));
      expect(fixture.componentInstance.value()).toBe('{"schema_version": 1}');
      expect(textarea().value).toBe('{"schema_version": 1}');
      expect(notice()).toBeNull();

      textarea().value = '{"editado": true}';
      textarea().dispatchEvent(new Event('input'));
      expect(fixture.componentInstance.value()).toBe('{"editado": true}');
    });

    it('la extensión se reconoce sin distinguir mayúsculas', async () => {
      await pick(new File(['{}'], 'YODA.JSON'));
      expect(fixture.componentInstance.value()).toBe('{}');
    });

    it('un archivo de exactamente 1 MiB se admite', async () => {
      const content = 'a'.repeat(MAX_FILE_BYTES);
      await pick(new File([content], 'justo.json'));
      expect(fixture.componentInstance.value().length).toBe(MAX_FILE_BYTES);
    });

    it('un archivo que no es .json se rechaza con un motivo y el editor no cambia', async () => {
      fixture.componentRef.setInput('value', '{"previo": true}');
      await fixture.whenStable();
      await pick(new File(['hola'], 'notas.txt'));
      expect(notice()).toContain('notas.txt');
      expect(notice()).toContain('.json');
      expect(fixture.componentInstance.value()).toBe('{"previo": true}');
    });

    it('un archivo de más de 1 MiB se rechaza con un motivo y el editor no cambia', async () => {
      fixture.componentRef.setInput('value', '{"previo": true}');
      await fixture.whenStable();
      await pick(new File(['a'.repeat(MAX_FILE_BYTES + 1)], 'grande.json'));
      expect(notice()).toContain('grande.json');
      expect(notice()).toContain('1 MiB');
      expect(fixture.componentInstance.value()).toBe('{"previo": true}');
    });

    it('el aviso se quita al volver a escribir', async () => {
      await pick(new File(['x'], 'notas.txt'));
      expect(notice()).not.toBeNull();
      textarea().value = '{}';
      textarea().dispatchEvent(new Event('input'));
      await fixture.whenStable();
      expect(notice()).toBeNull();
    });

    it('permite volver a elegir el mismo archivo', async () => {
      await pick(new File(['{}'], 'a.json'));
      expect(fileInput().value).toBe('');
    });
  });
});

describe('fileProblem', () => {
  it('admite un .json pequeño y rechaza el resto con un motivo', () => {
    expect(fileProblem({ name: 'a.json', size: 10 })).toBeNull();
    expect(fileProblem({ name: 'a.JSON', size: MAX_FILE_BYTES })).toBeNull();
    expect(fileProblem({ name: 'a.txt', size: 10 })).toMatch(/\.json/);
    expect(fileProblem({ name: 'a.json.bak', size: 10 })).toMatch(/\.json/);
    expect(fileProblem({ name: 'a', size: 10 })).toMatch(/\.json/);
    expect(fileProblem({ name: 'a.json', size: MAX_FILE_BYTES + 1 })).toMatch(/1 MiB/);
    expect(fileProblem({ name: 'a.json', size: Math.round(2.5 * MAX_FILE_BYTES) })).toContain('2,5 MiB');
  });
});
