import { Component, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { DocumentsReferenceModal } from './components/documents-reference-modal/documents-reference-modal';
import { UpdaterModal } from './components/updater-modal/updater-modal';
import { BRAND } from './core/brand';
import { DocumentsReference } from './core/documents-reference';
import { NotificationCenter } from './core/notifications';
import { UpdateCenter } from './core/updater';

@Component({
  selector: 'app-root',
  imports: [RouterLink, RouterLinkActive, RouterOutlet, UpdaterModal, DocumentsReferenceModal],
  templateUrl: './app.html',
})
export class App {
  protected readonly brand = BRAND;
  private readonly notifications = inject(NotificationCenter);
  protected readonly unread = this.notifications.unread;
  protected readonly updates = inject(UpdateCenter);
  private readonly documentsReference = inject(DocumentsReference);

  protected openUpdater(): void {
    this.updates.open();
  }

  protected openDocumentsReference(): void {
    this.documentsReference.open();
  }
}
