import { Component, computed, inject } from '@angular/core';
import { formatBytes, formatDate } from '../../core/api';
import { UpdateCenter } from '../../core/updater';

@Component({
  selector: 'app-updater-modal',
  templateUrl: './updater-modal.html',
  styleUrl: './updater-modal.css',
})
export class UpdaterModal {
  protected readonly updates = inject(UpdateCenter);
  protected readonly status = this.updates.status;

  protected readonly state = computed(() => this.status()?.State || 'idle');
  protected readonly progress = computed(() => {
    const s = this.status();
    if (!s) return 0;
    const total = s.ProgressTotal || s.ArtifactSize;
    if (!total) return 0;
    return Math.min(100, Math.round((s.ProgressWritten / total) * 100));
  });

  protected readonly formatBytes = formatBytes;
  protected readonly formatDate = formatDate;

  protected close(): void {
    this.updates.close();
  }

  protected check(): void {
    void this.updates.check();
  }

  protected install(): void {
    void this.updates.install();
  }

  protected restart(): void {
    void this.updates.restart();
  }

  protected skip(): void {
    void this.updates.skip();
  }

  protected retry(): void {
    if (this.status()?.ErrorStage === 'check') {
      void this.updates.check();
      return;
    }
    void this.updates.install();
  }

  protected stageLabel(stage: string): string {
    switch (stage) {
      case 'check':
        return 'comprobar si hay actualizaciones';
      case 'download':
        return 'descargar la actualización';
      case 'verify':
        return 'verificar la descarga';
      case 'install':
        return 'preparar la actualización';
      default:
        return 'completar la actualización';
    }
  }
}
