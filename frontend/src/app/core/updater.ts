import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';
import { Events } from '@wailsio/runtime';
import { UpdaterService, UpdateStateEvent, type UpdateStatus } from './api';

const BUSY_STATES = ['checking', 'downloading', 'verifying', 'installing'];

@Injectable({ providedIn: 'root' })
export class UpdateCenter {
  readonly status = signal<UpdateStatus | null>(null);
  readonly modalOpen = signal(false);
  readonly busy = computed(() => BUSY_STATES.includes(this.status()?.State || ''));
  readonly hasUpdate = computed(() => {
    const state = this.status()?.State;
    return state === 'available' || state === 'downloading' || state === 'verifying' || state === 'installing' || state === 'ready';
  });

  private stopEvent?: () => void;
  private startupTimer?: number;
  private intervalTimer?: number;

  constructor() {
    const destroyRef = inject(DestroyRef);
    void this.load();
    try {
      this.stopEvent = Events.On(UpdateStateEvent, (event) => {
        this.status.set(event.data);
      });
    } catch {
      // Fuera de Wails (tests) no hay eventos disponibles.
    }
    if (typeof window !== 'undefined') {
      // Comprobación silenciosa al iniciar: si falla o no hay novedades, no molesta.
      this.startupTimer = window.setTimeout(() => {
        void this.checkSilently();
      }, 4000);
      this.intervalTimer = window.setInterval(() => {
        const state = this.status()?.State;
        if (state && ['available', 'ready', ...BUSY_STATES].includes(state)) return;
        void this.checkSilently();
      }, 6 * 60 * 60 * 1000);
    }
    destroyRef.onDestroy(() => {
      this.stopEvent?.();
      if (this.startupTimer) window.clearTimeout(this.startupTimer);
      if (this.intervalTimer) window.clearInterval(this.intervalTimer);
    });
  }

  async load(): Promise<void> {
    try {
      this.status.set(await UpdaterService.Status());
    } catch {
      // Sin runtime de Wails o sin actualizador configurado.
    }
  }

  async checkSilently(): Promise<void> {
    try {
      const status = await UpdaterService.CheckSilently();
      if (status) this.status.set(status);
    } catch {
      // Sin conexión o sin actualizador: se ignora en la comprobación automática.
    }
  }

  async check(): Promise<void> {
    try {
      const status = await UpdaterService.Check();
      if (status) this.status.set(status);
    } catch {
      // El estado de error llega por el evento update-state.
    }
  }

  async install(): Promise<void> {
    try {
      const status = await UpdaterService.DownloadAndInstall();
      if (status) this.status.set(status);
    } catch {
      // El estado de error llega por el evento update-state.
    }
  }

  async restart(): Promise<void> {
    try {
      await UpdaterService.Restart();
    } catch {
      // Si falla el reinicio, la app sigue abierta; el evento de estado mostrará el error.
    }
  }

  async skip(): Promise<void> {
    try {
      const status = await UpdaterService.SkipVersion();
      if (status) this.status.set(status);
    } catch {
      // Si no hay actualización pendiente no hay nada que omitir.
    }
  }

  open(): void {
    this.modalOpen.set(true);
    if (!this.status()) void this.load();
  }

  close(): void {
    this.modalOpen.set(false);
  }
}
