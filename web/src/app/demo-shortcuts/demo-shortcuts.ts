import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { LucideBookOpen, LucideExternalLink, LucidePencil, LucidePlus, LucideUsers } from '@lucide/angular';
import { CharacterSummary } from '../services/api.types';

/** Accesos de la demo: ver y editar el personaje elegido, añadir uno nuevo y abrir la documentación de la API. */
@Component({
  selector: 'app-demo-shortcuts',
  imports: [RouterLink, LucideBookOpen, LucideExternalLink, LucidePencil, LucidePlus, LucideUsers],
  templateUrl: './demo-shortcuts.html',
  styleUrl: './demo-shortcuts.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DemoShortcuts {
  /** El personaje elegido en la demo, o null si no hay ninguno. */
  readonly character = input<CharacterSummary | null>(null);
}
