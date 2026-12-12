import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { LucideBadgeCheck } from '@lucide/angular';
import { DraftService } from '../services/draft.service';
import { ErrorList } from '../shared/error-list/error-list';
import { JsonEditor } from '../shared/json-editor/json-editor';

/**
 * Comprueba un JSON de personaje sin guardarlo: lo escribes, pegas o subes, y
 * dice si es válido o lista todos los errores con su ruta de campo.
 */
@Component({
  selector: 'app-character-check',
  imports: [JsonEditor, ErrorList, LucideBadgeCheck],
  providers: [DraftService],
  templateUrl: './character-check.html',
  styleUrl: './character-check.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CharacterCheck {
  protected readonly draft = inject(DraftService);
}
