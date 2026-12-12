import { ChangeDetectionStrategy, Component, effect, inject } from '@angular/core';
import { Router } from '@angular/router';
import { LucideBadgeCheck, LucideSave } from '@lucide/angular';
import { DraftService } from '../services/draft.service';
import { ErrorList } from '../shared/error-list/error-list';
import { JsonEditor } from '../shared/json-editor/json-editor';

/**
 * Añade un personaje nuevo: se escribe, pega o sube su JSON, se comprueba y
 * solo entonces se puede guardar. Si el alta va bien, se muestra su detalle.
 */
@Component({
  selector: 'app-character-add',
  imports: [JsonEditor, ErrorList, LucideBadgeCheck, LucideSave],
  providers: [DraftService],
  templateUrl: './character-add.html',
  styleUrl: './character-add.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CharacterAdd {
  protected readonly draft = inject(DraftService);
  private readonly router = inject(Router);

  constructor() {
    effect(() => {
      const created = this.draft.saved();
      // `created` en el estado de la navegación hace que el detalle confirme el alta.
      if (created) void this.router.navigate(['/personajes', created.id], { state: { created: true } });
    });
  }
}
