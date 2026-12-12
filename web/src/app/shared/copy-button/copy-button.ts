import { ChangeDetectionStrategy, Component, DestroyRef, inject, input, signal } from '@angular/core';
import { LucideCheck, LucideCopy } from '@lucide/angular';

/** Milisegundos que se muestra «Copiado» antes de volver a «Copiar». */
const CONFIRMATION_MS = 2000;

/**
 * Copia un texto al portapapeles. Confirma «Copiado» y, si el navegador no lo
 * permite (el portapapeles exige HTTPS o `localhost`, y puede estar denegado),
 * explica que no se pudo: el texto sigue visible para copiarlo a mano.
 */
@Component({
  selector: 'app-copy-button',
  imports: [LucideCheck, LucideCopy],
  templateUrl: './copy-button.html',
  styleUrl: './copy-button.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CopyButton {
  /** El texto que se copia, tal cual. */
  readonly text = input.required<string>();
  /** Qué se copia, para los lectores de pantalla («Copiar el resultado de Chiquito»). */
  readonly label = input('Copiar');

  protected readonly state = signal<'idle' | 'copied' | 'failed'>('idle');
  private timer?: ReturnType<typeof setTimeout>;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  protected async copy(): Promise<void> {
    clearTimeout(this.timer);
    try {
      await navigator.clipboard.writeText(this.text());
      this.state.set('copied');
    } catch {
      // Sin API, sin permiso o sin contexto seguro: se avisa y no se oculta el texto.
      this.state.set('failed');
    }
    this.timer = setTimeout(() => this.state.set('idle'), CONFIRMATION_MS);
  }
}
