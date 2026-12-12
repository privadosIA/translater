import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { LucideDrama } from '@lucide/angular';
import { TokenField } from './token-field/token-field';

/** Estructura de la aplicación: cabecera con la navegación y el token, y el contenido de cada página. */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, TokenField, LucideDrama],
  templateUrl: './app.html',
  styleUrl: './app.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class App {}
