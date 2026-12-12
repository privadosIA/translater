import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { CharacterOrigin } from '../../services/api.types';

const LABELS: Record<CharacterOrigin, string> = {
  builtin: 'De serie',
  custom: 'Creado por ti',
  modified: 'Modificado',
};

/** La etiqueta de origen de un personaje: de serie, creado por ti o modificado. */
@Component({
  selector: 'app-origin-badge',
  templateUrl: './origin-badge.html',
  styleUrl: './origin-badge.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OriginBadge {
  readonly origin = input.required<CharacterOrigin>();

  protected readonly label = computed(() => LABELS[this.origin()] ?? this.origin());
}
