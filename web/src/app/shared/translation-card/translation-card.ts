import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { CopyButton } from '../copy-button/copy-button';

/**
 * Un resultado de traducción: una etiqueta, el texto y el botón de copiar; o,
 * si esa traducción falló, el motivo. El texto se pinta siempre como texto,
 * nunca como HTML: viene de un motor que transforma lo que escribió la persona.
 */
@Component({
  selector: 'app-translation-card',
  imports: [CopyButton],
  templateUrl: './translation-card.html',
  styleUrl: './translation-card.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TranslationCard {
  /** Qué resultado es: «Intensidad 3», «Chiquito», «Resultado»… */
  readonly label = input.required<string>();
  /** El texto traducido. Se ignora si hay `error`. */
  readonly text = input('');
  /** Datos secundarios, como «Intensidad 3 · semilla 1». */
  readonly meta = input('');
  /** El motivo del fallo de esta traducción, si falló. */
  readonly error = input<string | null>(null);
}
