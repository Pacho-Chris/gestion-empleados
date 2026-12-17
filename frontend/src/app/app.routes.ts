import { Routes } from '@angular/router';
import { BRAND } from './core/brand';

export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'usuarios' },
  {
    path: 'usuarios',
    title: `${BRAND.short} · ${BRAND.name}`,
    loadComponent: () => import('./pages/users/users').then((m) => m.Users),
  },
  {
    path: 'usuarios/:id',
    title: `Ficha de empleado · ${BRAND.name}`,
    loadComponent: () => import('./pages/user-detail/user-detail').then((m) => m.UserDetail),
  },
  {
    path: 'pendientes',
    title: `Quién debe qué · ${BRAND.name}`,
    loadComponent: () => import('./pages/pending/pending').then((m) => m.Pending),
  },
  {
    path: 'compartir',
    title: `Compartir · ${BRAND.name}`,
    loadComponent: () => import('./pages/share/share').then((m) => m.Share),
  },
  {
    path: 'notificaciones',
    title: `Notificaciones · ${BRAND.name}`,
    loadComponent: () => import('./pages/notifications/notifications').then((m) => m.Notifications),
  },
  { path: '**', redirectTo: 'usuarios' },
];
