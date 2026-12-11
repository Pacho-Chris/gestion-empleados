import { Injectable, signal } from '@angular/core';
import { Events } from '@wailsio/runtime';
import { NotificationService, type Notification } from './api';

@Injectable({ providedIn: 'root' })
export class NotificationCenter {
  readonly unread = signal(0);
  readonly items = signal<Notification[]>([]);
  readonly loading = signal(false);

  private stopEvent?: () => void;

  constructor() {
    void this.refresh();
    try {
      this.stopEvent = Events.On('notification', () => {
        void this.refresh();
      });
    } catch {
      // Fuera de Wails (tests) no hay eventos disponibles.
    }
  }

  async refresh(): Promise<void> {
    this.loading.set(true);
    try {
      const [count, list] = await Promise.all([
        NotificationService.UnreadCount(),
        NotificationService.List(100),
      ]);
      this.unread.set(count ?? 0);
      this.items.set(list ?? []);
    } catch {
      // La app aún no está lista o estamos en un test sin runtime.
    } finally {
      this.loading.set(false);
    }
  }

  async markRead(item: Notification): Promise<void> {
    if (item.Read) return;
    try {
      await NotificationService.MarkRead(item.ID);
      await this.refresh();
    } catch {
      // Si falla, la navegación sigue siendo válida.
    }
  }

  async markAllRead(): Promise<void> {
    try {
      await NotificationService.MarkAllRead();
      await this.refresh();
    } catch {
      // Sin runtime no hay nada que marcar.
    }
  }
}
