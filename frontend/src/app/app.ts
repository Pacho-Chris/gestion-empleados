import { Component, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { DocumentsReferenceModal } from './components/documents-reference-modal/documents-reference-modal';
import { UpdaterService } from './core/api';
import { BRAND } from './core/brand';
import { DocumentsReference } from './core/documents-reference';
import { NotificationCenter } from './core/notifications';

@Component({
  selector: 'app-root',
  imports: [RouterLink, RouterLinkActive, RouterOutlet, DocumentsReferenceModal],
  templateUrl: './app.html',
})
export class App {
  protected readonly brand = BRAND;
  private readonly notifications = inject(NotificationCenter);
  protected readonly unread = this.notifications.unread;
  private readonly documentsReference = inject(DocumentsReference);

  protected checkUpdates(): void {
    void UpdaterService.CheckForUpdates().catch(() => {});
  }

  protected openDocumentsReference(): void {
    this.documentsReference.open();
  }
}
