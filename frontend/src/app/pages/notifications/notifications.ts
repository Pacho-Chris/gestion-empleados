import { Component, OnInit, inject } from '@angular/core';
import { Router } from '@angular/router';
import { formatDate, type Notification } from '../../core/api';
import { NotificationCenter } from '../../core/notifications';

@Component({
  selector: 'app-notifications',
  templateUrl: './notifications.html',
  styleUrl: './notifications.css',
})
export class Notifications implements OnInit {
  private readonly center = inject(NotificationCenter);
  private readonly router = inject(Router);

  protected readonly items = this.center.items;
  protected readonly unread = this.center.unread;
  protected readonly loading = this.center.loading;
  protected readonly formatDate = formatDate;

  ngOnInit(): void {
    void this.center.refresh();
  }

  protected async open(item: Notification): Promise<void> {
    await this.center.markRead(item);
    if (item.Link) {
      await this.router.navigateByUrl(item.Link);
    }
  }

  protected async markAll(): Promise<void> {
    await this.center.markAllRead();
  }
}
