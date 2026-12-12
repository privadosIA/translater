import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { LucideKeyRound } from '@lucide/angular';
import { WriteTokenService } from '../services/write-token.service';

/**
 * Campo de la cabecera para el token de escritura. El valor vive solo en
 * memoria (WriteTokenService): no se guarda en el navegador y el campo no lo
 * muestra en claro.
 */
@Component({
  selector: 'app-token-field',
  imports: [LucideKeyRound],
  templateUrl: './token-field.html',
  styleUrl: './token-field.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TokenField {
  protected readonly writeToken = inject(WriteTokenService);

  protected onInput(event: Event): void {
    this.writeToken.set((event.target as HTMLInputElement).value);
  }
}
