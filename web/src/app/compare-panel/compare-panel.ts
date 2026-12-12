import { ChangeDetectionStrategy, Component, ElementRef, afterRenderEffect, computed, inject, input } from '@angular/core';
import { CompareRow } from '../services/demo.service';
import { AutoAnimate } from '../shared/auto-animate/auto-animate';
import { staggerIn } from '../shared/motion/stagger-in';
import { TranslationCard } from '../shared/translation-card/translation-card';

/**
 * Una comparación: el mismo texto traducido de varias formas, con un resultado
 * etiquetado por fila y, si no había semilla fijada, la que se eligió al azar
 * para que se pueda repetir. Un fallo se queda en su fila.
 */
@Component({
  selector: 'app-compare-panel',
  imports: [TranslationCard, AutoAnimate],
  templateUrl: './compare-panel.html',
  styleUrl: './compare-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ComparePanel {
  readonly title = input.required<string>();
  readonly rows = input.required<CompareRow[]>();
  /** La semilla que compartieron todas las peticiones. */
  readonly seed = input.required<number>();
  /** Verdadero si la semilla se eligió al azar porque no había ninguna fijada. */
  readonly random = input(false);

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected readonly failures = computed(() => this.rows().filter((r) => r.status === 'error').length);

  constructor() {
    // Los resultados entran uno detrás de otro cada vez que llega una comparación nueva.
    afterRenderEffect(() => {
      this.rows();
      staggerIn(this.host.nativeElement.querySelectorAll('.item'));
    });
  }
}
