import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Problem } from '../../services/api.types';
import { AutoAnimate } from '../auto-animate/auto-animate';

/**
 * Lista los errores de validación con su archivo, la ruta del campo y el
 * mensaje. Es una región de alerta: los lectores de pantalla la anuncian cuando
 * aparece o cambia.
 */
@Component({
  selector: 'app-error-list',
  imports: [AutoAnimate],
  templateUrl: './error-list.html',
  styleUrl: './error-list.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ErrorList {
  readonly errors = input.required<Problem[]>();

  protected readonly summary = computed(() => {
    const n = this.errors().length;
    return n === 1 ? 'Se ha encontrado 1 error' : `Se han encontrado ${n} errores`;
  });
}
