import { Component, signal } from '@angular/core';
import {
  BackupService,
  describeError,
  formatBytes,
  formatDate,
  type BackupInfo,
  type IntegrityReport,
  type RestoreResult,
} from '../../core/api';

@Component({
  selector: 'app-backups',
  templateUrl: './backups.html',
  styleUrl: './backups.css',
})
export class Backups {
  protected readonly createBusy = signal(false);
  protected readonly selectBusy = signal(false);
  protected readonly restoreBusy = signal(false);
  protected readonly integrityBusy = signal(false);

  protected readonly created = signal<BackupInfo | null>(null);
  protected readonly selected = signal<BackupInfo | null>(null);
  protected readonly restoreModalOpen = signal(false);
  protected readonly restoreResult = signal<RestoreResult | null>(null);
  protected readonly integrity = signal<IntegrityReport | null>(null);

  protected readonly error = signal('');
  protected readonly notice = signal('');

  protected readonly formatDate = formatDate;
  protected readonly formatBytes = formatBytes;

  protected async createBackup(): Promise<void> {
    if (this.createBusy()) return;
    this.createBusy.set(true);
    this.error.set('');
    this.notice.set('');
    this.created.set(null);
    try {
      const info = await BackupService.CreateBackup();
      if (info.Path) {
        this.created.set(info);
        this.notice.set(`Respaldo creado correctamente en ${info.Path}`);
      }
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.createBusy.set(false);
    }
  }

  protected async selectBackup(): Promise<void> {
    if (this.selectBusy() || this.restoreBusy()) return;
    this.selectBusy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const info = await BackupService.SelectBackupForRestore();
      if (info.Path) {
        this.selected.set(info);
        this.restoreModalOpen.set(true);
      }
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.selectBusy.set(false);
    }
  }

  protected closeRestoreModal(): void {
    if (this.restoreBusy()) return;
    this.restoreModalOpen.set(false);
    this.selected.set(null);
  }

  protected async confirmRestore(): Promise<void> {
    const info = this.selected();
    if (!info || this.restoreBusy()) return;
    this.restoreBusy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const result = await BackupService.RestoreBackup(info.Path);
      this.restoreModalOpen.set(false);
      this.selected.set(null);
      this.restoreResult.set(result);
      this.notice.set(result.Message || 'Restauración preparada.');
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.restoreBusy.set(false);
    }
  }

  protected async checkIntegrity(): Promise<void> {
    if (this.integrityBusy()) return;
    this.integrityBusy.set(true);
    this.error.set('');
    try {
      this.integrity.set(await BackupService.CheckIntegrity());
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.integrityBusy.set(false);
    }
  }

  protected moreCount(total: number, listed: string[] | null | undefined): number {
    return Math.max(0, total - (listed?.length ?? 0));
  }
}
