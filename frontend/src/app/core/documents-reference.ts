import { Service, signal } from '@angular/core';
import { SettingsService, describeError, type DocumentDef } from './api';

@Service()
export class DocumentsReference {
  readonly modalOpen = signal(false);
  readonly loading = signal(false);
  readonly error = signal('');
  readonly documents = signal<DocumentDef[]>([]);

  private loaded = false;

  open(): void {
    this.modalOpen.set(true);
    if (!this.loaded) void this.reload();
  }

  close(): void {
    this.modalOpen.set(false);
  }

  async reload(): Promise<void> {
    this.loading.set(true);
    this.error.set('');
    try {
      const catalog = await SettingsService.Catalog();
      this.documents.set(catalog?.Documents ?? []);
      this.loaded = true;
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.loading.set(false);
    }
  }
}
