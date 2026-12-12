import { Routes } from '@angular/router';

export const routes: Routes = [
  {
    path: '',
    pathMatch: 'full',
    title: 'Traducir',
    loadComponent: () => import('./translate-demo/translate-demo').then((m) => m.TranslateDemo),
  },
  {
    path: 'personajes',
    pathMatch: 'full',
    title: 'Personajes',
    loadComponent: () => import('./character-list/character-list').then((m) => m.CharacterList),
  },
  {
    path: 'personajes/:id',
    title: 'Detalle del personaje',
    loadComponent: () => import('./character-detail/character-detail').then((m) => m.CharacterDetail),
  },
  {
    path: 'personajes/:id/editar',
    title: 'Editar un personaje',
    loadComponent: () => import('./character-edit/character-edit').then((m) => m.CharacterEdit),
  },
  {
    path: 'comprobar',
    title: 'Comprobar un JSON',
    loadComponent: () => import('./character-check/character-check').then((m) => m.CharacterCheck),
  },
  {
    path: 'anadir',
    title: 'Añadir un personaje',
    loadComponent: () => import('./character-add/character-add').then((m) => m.CharacterAdd),
  },
  {
    path: '**',
    title: 'No encontrado',
    loadComponent: () => import('./not-found/not-found').then((m) => m.NotFound),
  },
];
