import { Component, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { UpdaterModal } from './components/updater-modal/updater-modal';
import { BRAND } from './core/brand';
import { NotificationCenter } from './core/notifications';
import { UpdateCenter } from './core/updater';

@Component({
  selector: 'app-root',
  imports: [RouterLink, RouterLinkActive, RouterOutlet, UpdaterModal],
  templateUrl: './app.html',
})
export class App {
  protected readonly brand = BRAND;
  private readonly notifications = inject(NotificationCenter);
  protected readonly unread = this.notifications.unread;
  protected readonly updates = inject(UpdateCenter);

  protected openUpdater(): void {
    this.updates.open();
  }
}
