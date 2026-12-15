import { Component, OnDestroy, OnInit, computed, signal } from '@angular/core';
import { Events } from "@wailsio/runtime";
import {
  CaptureMode,
  SettingsService,
  ShareService,
  ShareStateEvent,
  TunnelService,
  copyText,
  describeError,
  formatDate,
  type Catalog,
  type DocumentDef,
  type FieldDef,
  type PortalPolicy,
  type ShareState,
  type TunnelConfigInput,
  type TunnelSettings,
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

  protected readonly tunnel = signal<TunnelSettings | null>(null);
  protected readonly tunnelMode = signal('quick');
  protected readonly tunnelPublicUrl = signal('');
  protected readonly tunnelToken = signal('');
  protected readonly tunnelBusy = signal(false);
  protected readonly tunnelChecking = signal(false);
  protected readonly tunnelTesting = signal(false);
  protected readonly tunnelError = signal('');
  protected readonly tunnelNotice = signal('');
  protected readonly configOpen = signal(false);
  protected readonly configError = signal('');
  protected readonly configNotice = signal('');
  protected readonly testLink = signal('');

  protected readonly editableFields = computed<FieldDef[]>(() => this.catalog()?.Fields ?? []);
  protected readonly documents = computed<DocumentDef[]>(() => this.catalog()?.Documents ?? []);
  protected readonly binaryInstalled = computed(() => this.tunnel()?.Binary.Installed === true);
  protected readonly shareBusyState = computed(() => !!this.share()?.Active || !!this.share()?.Connecting);
  protected readonly selectedNamed = computed(() => this.tunnelMode() === 'named');
  protected readonly namedReady = computed(() => {
    const settings = this.tunnel();
    return !!settings && settings.HasToken && !!settings.PublicURL;
  });
  protected readonly needsNamedConfig = computed(() => this.selectedNamed() && !this.namedReady());
  protected readonly modeLocked = computed(() => this.shareBusyState() || this.tunnelBusy());
  protected readonly canGenerate = computed(
    () =>
      !!this.tunnel() &&
      this.binaryInstalled() &&
      !this.needsNamedConfig() &&
      !this.tunnelBusy() &&
      this.tunnel()?.Mode === this.tunnelMode(),
  );

  protected modeLabel(mode: string | null | undefined): string {
    return mode === 'named' ? 'Túnel nombrado' : 'Enlace rápido';
  }

  private stopShareEvents?: () => void;

  ngOnInit(): void {
    void this.load();
    void this.loadPolicy();
    void this.loadTunnel();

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

  protected async loadTunnel(): Promise<void> {
    try {
      this.applyTunnel(await TunnelService.Settings());
    } catch (err) {
      this.tunnelError.set(describeError(err));
    }
  }

  private applyTunnel(settings: TunnelSettings): void {
    this.tunnel.set(settings);
    this.tunnelMode.set(settings.Mode || 'quick');
    this.tunnelPublicUrl.set(settings.PublicURL || '');
    this.tunnelToken.set('');
  }

  protected async setTunnelMode(mode: string): Promise<void> {
    if (this.modeLocked() || this.tunnelTesting()) return;
    this.tunnelError.set('');
    this.tunnelNotice.set('');
    this.tunnelMode.set(mode);

    const savedMode = this.tunnel()?.Mode || 'quick';
    if (mode === savedMode) return;
    if (mode === 'named' && !this.namedReady()) return;

    const saved = await this.persistMode(mode, '', this.tunnelPublicUrl(), 'card');
    if (!saved) {
      this.tunnelMode.set(savedMode);
    }
  }

  protected onTunnelUrl(event: Event): void {
    this.tunnelPublicUrl.set((event.target as HTMLInputElement).value);
  }

  protected onTunnelToken(event: Event): void {
    this.tunnelToken.set((event.target as HTMLInputElement).value);
  }

  protected openTunnelConfig(): void {
    if (this.modeLocked() || this.tunnelTesting()) return;
    this.configError.set('');
    this.configNotice.set('');
    this.testLink.set('');
    this.tunnelToken.set('');
    this.tunnelPublicUrl.set(this.tunnel()?.PublicURL || '');
    this.tunnelMode.set('named');
    this.configOpen.set(true);
  }

  protected closeTunnelConfig(): void {
    if (this.tunnelBusy() || this.tunnelTesting()) return;
    this.configOpen.set(false);
    this.configError.set('');
    this.configNotice.set('');
    this.testLink.set('');
  }

  protected async recheckBinary(): Promise<void> {
    this.tunnelChecking.set(true);
    this.tunnelError.set('');
    this.tunnelNotice.set('');
    try {
      const settings = await TunnelService.Settings();
      this.tunnel.update((prev) => (prev ? { ...prev, Binary: settings.Binary } : settings));
      if (settings.Binary.Installed) {
        this.tunnelNotice.set('cloudflared detectado correctamente.');
      } else {
        this.tunnelError.set(settings.Binary.Message);
      }
    } catch (err) {
      this.tunnelError.set(describeError(err));
    } finally {
      this.tunnelChecking.set(false);
    }
  }

  private async persistMode(
    mode: string,
    token: string,
    publicUrl: string,
    target: 'card' | 'modal',
  ): Promise<boolean> {
    this.tunnelBusy.set(true);
    if (target === 'card') {
      this.tunnelError.set('');
    } else {
      this.configError.set('');
    }
    try {
      const input: TunnelConfigInput = {
        Mode: mode,
        NamedToken: token,
        PublicURL: publicUrl,
      };
      const saved = await TunnelService.SaveConfig(input);
      this.applyTunnel(saved);
      return true;
    } catch (err) {
      const message = describeError(err);
      if (target === 'card') {
        this.tunnelError.set(message);
      } else {
        this.configError.set(message);
      }
      return false;
    } finally {
      this.tunnelBusy.set(false);
    }
  }

  protected async saveNamedTunnel(): Promise<void> {
    this.configError.set('');
    this.configNotice.set('');
    this.testLink.set('');
    const saved = await this.persistMode('named', this.tunnelToken(), this.tunnelPublicUrl(), 'modal');
    if (!saved) return;
    this.configOpen.set(false);
    this.tunnelError.set('');
    this.tunnelNotice.set('Túnel nombrado guardado. Se usará al compartir.');
  }

  protected async testTunnel(): Promise<void> {
    this.configError.set('');
    this.configNotice.set('');
    this.testLink.set('');
    const saved = await this.persistMode('named', this.tunnelToken(), this.tunnelPublicUrl(), 'modal');
    if (!saved) return;
    this.tunnelTesting.set(true);
    try {
      const link = await TunnelService.TestConfig();
      this.testLink.set(link);
      this.configNotice.set('Conexión verificada correctamente.');
    } catch (err) {
      this.configError.set(describeError(err));
    } finally {
      this.tunnelTesting.set(false);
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

  protected isCameraOnly(doc: DocumentDef): boolean {
    return doc.Capture === CaptureMode.CaptureFace;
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
    if (!this.binaryInstalled()) {
      this.error.set('Instala cloudflared antes de generar un enlace.');
      return;
    }
    if (this.needsNamedConfig() || this.tunnel()?.Mode !== this.tunnelMode()) {
      this.error.set('Configura el túnel nombrado antes de generar un enlace.');
      return;
    }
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
