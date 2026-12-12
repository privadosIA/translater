import { ChangeDetectionStrategy, Component, input, model, signal } from '@angular/core';
import { LucideFileText, LucideFileUp } from '@lucide/angular';

/** Tamaño máximo de un archivo subido: el mismo 1 MiB que acepta la API. */
export const MAX_FILE_BYTES = 1024 * 1024;

/** Un paquete mínimo válido, para empezar a escribir un personaje. */
export const MINIMAL_TEMPLATE = `{
  "schema_version": 1,
  "meta": {
    "id": "mi-personaje",
    "name": "Mi personaje",
    "description": "Cuenta en una frase cómo habla.",
    "default_intensity": 3
  }
}
`;

/** Por qué no se admite un archivo, o null si se admite. */
export function fileProblem(file: { name: string; size: number }): string | null {
  if (!file.name.toLowerCase().endsWith('.json')) {
    return `«${file.name}» no es un archivo .json. Elige un archivo con la extensión .json.`;
  }
  if (file.size > MAX_FILE_BYTES) {
    const mib = (file.size / MAX_FILE_BYTES).toFixed(1).replace('.', ',');
    return `«${file.name}» pesa ${mib} MiB y el máximo es 1 MiB.`;
  }
  return null;
}

let nextId = 0;

/**
 * Editor del JSON de un personaje: un área de texto, un botón para subir un
 * archivo `.json` (hasta 1 MiB) y otro para empezar desde una plantilla mínima.
 * El texto es `value`, que se enlaza en los dos sentidos: `[(value)]="texto"`.
 */
@Component({
  selector: 'app-json-editor',
  imports: [LucideFileText, LucideFileUp],
  templateUrl: './json-editor.html',
  styleUrl: './json-editor.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class JsonEditor {
  readonly value = model('');
  readonly label = input('JSON del personaje');
  /** Si se ofrece «Usar plantilla». Al editar un personaje existente se oculta: sustituiría su contenido y su `id`. */
  readonly template = input(true);

  protected readonly notice = signal<string | null>(null);
  protected readonly textareaId = `json-editor-${nextId++}`;
  protected readonly fileInputId = `json-editor-file-${nextId}`;

  protected onInput(event: Event): void {
    this.value.set((event.target as HTMLTextAreaElement).value);
    this.notice.set(null);
  }

  protected useTemplate(): void {
    this.value.set(MINIMAL_TEMPLATE);
    this.notice.set(null);
  }

  protected async onFile(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = ''; // para poder volver a elegir el mismo archivo
    if (!file) return;

    const problem = fileProblem(file);
    if (problem) {
      this.notice.set(problem);
      return;
    }
    try {
      this.value.set(await file.text());
      this.notice.set(null);
    } catch {
      this.notice.set(`No se pudo leer «${file.name}».`);
    }
  }
}
