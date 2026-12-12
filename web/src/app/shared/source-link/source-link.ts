import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/**
 * Muestra una fuente de un personaje: un enlace si es una URL http o https y
 * texto en cualquier otro caso (una nota, o un esquema como `javascript:`).
 */
@Component({
  selector: 'app-source-link',
  templateUrl: './source-link.html',
  styleUrl: './source-link.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SourceLink {
  readonly source = input.required<string>();

  /** La URL a la que enlazar, o null si la fuente se muestra como texto. */
  protected readonly href = computed(() => {
    const text = this.source().trim();
    // Solo una URL sola: si lleva espacios es una nota que menciona una dirección.
    if (!/^https?:\/\/\S+$/i.test(text)) return null;
    try {
      const url = new URL(text);
      return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null;
    } catch {
      return null;
    }
  });
}
