import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { LucideLanguages, LucideLayers, LucideUsers } from '@lucide/angular';
import { ComparePanel } from '../compare-panel/compare-panel';
import { DemoShortcuts } from '../demo-shortcuts/demo-shortcuts';
import { MAX_TEXT_BYTES, DemoService } from '../services/demo.service';
import { ServerSummary } from '../server-summary/server-summary';
import { TranslationCard } from '../shared/translation-card/translation-card';

/** Frases para probar sin escribir nada. */
export const EXAMPLES = [
  'Hola amigo, ¿cómo estás? Hace mucho que no nos vemos.',
  'No puedo ir hoy: tengo mucho trabajo y estoy muy cansado.',
  'Buenos días, ¿puede decirme dónde está la estación?',
];

/** La pantalla de inicio: traducir un texto, compararlo y moverse a añadir o modificar personajes. */
@Component({
  selector: 'app-translate-demo',
  imports: [
    RouterLink,
    ComparePanel,
    DemoShortcuts,
    ServerSummary,
    TranslationCard,
    LucideLanguages,
    LucideLayers,
    LucideUsers,
  ],
  providers: [DemoService],
  templateUrl: './translate-demo.html',
  styleUrl: './translate-demo.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TranslateDemo {
  protected readonly demo = inject(DemoService);
  protected readonly examples = EXAMPLES;
  protected readonly levels = [1, 2, 3, 4, 5];
  protected readonly maxBytes = MAX_TEXT_BYTES;

  constructor() {
    this.demo.load();
  }

  protected onText(event: Event): void {
    this.demo.setText((event.target as HTMLTextAreaElement).value);
  }

  protected onSeed(event: Event): void {
    this.demo.setSeed((event.target as HTMLInputElement).value);
  }

  protected onCharacter(event: Event): void {
    this.demo.chooseCharacter((event.target as HTMLSelectElement).value);
  }

  protected onSubmit(event: Event): void {
    event.preventDefault();
    this.demo.translate();
  }
}
