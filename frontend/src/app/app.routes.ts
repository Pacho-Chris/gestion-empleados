import { Routes } from '@angular/router';
import { BRAND } from './core/brand';

export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'inicio' },
  {
    path: 'inicio',
    title: `Inicio · ${BRAND.name}`,
    loadComponent: () => import('./pages/dashboard/dashboard').then((m) => m.Dashboard),
  },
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
  {
    path: 'respaldos',
    title: `Respaldos · ${BRAND.name}`,
    loadComponent: () => import('./pages/backups/backups').then((m) => m.Backups),
  },
  { path: '**', redirectTo: 'inicio' },
];
