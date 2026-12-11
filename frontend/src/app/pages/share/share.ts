import { Component, OnDestroy, OnInit, computed, signal } from '@angular/core';
import { Events } from "@wailsio/runtime";
import {
  CaptureMode,
  SettingsService,
  ShareService,
  ShareStateEvent,
  copyText,
  describeError,
  formatDate,
  type Catalog,
  type DocumentDef,
  type FieldDef,
  type PortalPolicy,
  type ShareState,
} from '../../core/api';

@Component({
  selector: 'app-share',
  templateUrl: './share.html',
  styleUrl: './share.css',
})
export class Share implements OnInit, OnDestroy {
  protected readonly share = signal<ShareState | null>(null);
  protected readonly loading = signal(true);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly ttl = signal(24);
  protected readonly copied = signal(false);
  protected readonly formatDate = formatDate;

  protected readonly catalog = signal<Catalog | null>(null);
  protected readonly policy = signal<PortalPolicy | null>(null);
  protected readonly policyBusy = signal(false);
  protected readonly policyError = signal('');
  protected readonly policyNotice = signal('');

  protected readonly editableFields = computed<FieldDef[]>(() => this.catalog()?.Fields ?? []);
  protected readonly documents = computed<DocumentDef[]>(() => this.catalog()?.Documents ?? []);

  private stopShareEvents?: () => void;

  ngOnInit(): void {
    void this.load();
    void this.loadPolicy();

    this.stopShareEvents = Events.On(ShareStateEvent, (event) => {
      this.share.set(event.data)
    })
  }

  ngOnDestroy(): void {
    this.stopShareEvents?.()
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      this.share.set(await ShareService.State());
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.loading.set(false);
    }
  }

  protected async loadPolicy(): Promise<void> {
    try {
      const [catalog, policy] = await Promise.all([
        SettingsService.Catalog(),
        SettingsService.GetPortalPolicy(),
      ]);
      this.catalog.set(catalog);
      this.policy.set(policy);
    } catch (err) {
      this.policyError.set(describeError(err));
    }
  }

  protected fieldEnabled(key: string): boolean {
    return (this.policy()?.EditableFields ?? []).includes(key);
  }

  protected docVisible(key: string): boolean {
    return (this.policy()?.VisibleDocs ?? []).includes(key);
  }

  protected isFileOnly(doc: DocumentDef): boolean {
    return doc.Capture === CaptureMode.CaptureFile;
  }

  protected uploadEnabled(key: string): boolean {
    return (this.policy()?.AllowUploadDocs ?? []).includes(key);
  }

  protected uploadMode(key: string): 'upload' | 'live' {
    return this.uploadEnabled(key) ? 'upload' : 'live';
  }

  protected setUploadMode(key: string, event: Event): void {
    const upload = (event.target as HTMLSelectElement).value === 'upload';
    this.policy.update((policy) => {
      if (!policy) return policy;
      const current = policy.AllowUploadDocs ?? [];
      const docs = upload ? [...current, key] : current.filter((item) => item !== key);
      return { ...policy, AllowUploadDocs: docs };
    });
  }

  protected toggleField(key: string, event: Event): void {
    const checked = (event.target as HTMLInputElement).checked;
    this.policy.update((policy) => {
      if (!policy) return policy;
      const current = policy.EditableFields ?? [];
      const fields = checked ? [...current, key] : current.filter((item) => item !== key);
      return { ...policy, EditableFields: fields };
    });
  }

  protected toggleDoc(key: string, required: boolean, event: Event): void {
    if (required) return;
    const checked = (event.target as HTMLInputElement).checked;
    this.policy.update((policy) => {
      if (!policy) return policy;
      const current = policy.VisibleDocs ?? [];
      const docs = checked ? [...current, key] : current.filter((item) => item !== key);
      return { ...policy, VisibleDocs: docs };
    });
  }

  protected async savePolicy(): Promise<void> {
    const policy = this.policy();
    if (!policy) return;
    this.policyBusy.set(true);
    this.policyError.set('');
    this.policyNotice.set('');
    try {
      const saved = await SettingsService.SavePortalPolicy(policy);
      this.policy.set(saved);
      this.policyNotice.set('Configuración del portal guardada.');
    } catch (err) {
      this.policyError.set(describeError(err));
    } finally {
      this.policyBusy.set(false);
    }
  }

  protected onTtl(event: Event): void {
    this.ttl.set(Number((event.target as HTMLSelectElement).value));
  }

  protected async generate(): Promise<void> {
    this.busy.set(true);
    this.error.set('');
    this.copied.set(false);
    try {
      this.share.set(await ShareService.Create(this.ttl()));
    } catch (err) {
      this.error.set(describeError(err));
      this.share.set(await ShareService.State());
    } finally {
      this.busy.set(false);
    }
  }

  protected async stopSharing(): Promise<void> {
    const connecting = this.share()?.Connecting;
    const message = connecting
      ? '¿Cancelar la conexión con Cloudflare?'
      : '¿Dejar de compartir? El enlace dejará de funcionar y se cerrarán las sesiones abiertas.';
    if (!confirm(message)) return;

    this.busy.set(true);
    this.error.set('');
    try {
      await ShareService.StopSharing();
      this.share.set(await ShareService.State());
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.busy.set(false);
    }
  }

  protected async copyLink(): Promise<void> {
    const link = this.share()?.Link;
    if (!link) return;
    await copyText(link);
    this.copied.set(true);
    setTimeout(() => this.copied.set(false), 1800);
  }
}
