import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { UserForm } from '../../components/user-form/user-form';
import {
  ExportService,
  ImportService,
  SettingsService,
  UserService,
  bytesToBase64,
  copyText,
  credentialsMessage,
  describeError,
  fichaComplete,
  formatDate,
  fullName,
  initials,
  requiredDocCount,
  shareCredentialsWhatsApp,
  whatsappDigits,
  type Catalog,
  type CreatedUser,
  type ImportPreview,
  type ImportStatus,
  type User,
  type UserInput,
} from '../../core/api';

@Component({
  selector: 'app-users',
  imports: [RouterLink, UserForm],
  templateUrl: './users.html',
})
export class Users implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  protected readonly users = signal<User[]>([]);
  protected readonly catalog = signal<Catalog | null>(null);
  protected readonly loading = signal(true);
  protected readonly error = signal('');
  protected readonly query = signal('');
  protected readonly createOpen = signal(false);
  protected readonly busy = signal(false);
  protected readonly created = signal<CreatedUser | null>(null);
  protected readonly copied = signal(false);
  protected readonly exportBusy = signal(false);
  protected readonly exportNotice = signal('');

  protected readonly importStatus = signal<ImportStatus | null>(null);
  protected readonly importOpen = signal(false);
  protected readonly importBusy = signal(false);
  protected readonly importError = signal('');
  protected readonly importFileName = signal('');
  protected readonly importPreview = signal<ImportPreview | null>(null);
  protected readonly importNotice = signal('');
  protected readonly promptCopied = signal(false);

  private importData = '';

  protected readonly filtered = computed(() => {
    const q = this.query().trim().toLowerCase();
    const list = this.users();
    if (!q) return list;
    return list.filter((user) =>
      [user.Username, user.FullName, user.Email, user.PersonalEmail, user.CedulaNumber, user.PassportNumber, user.Position, user.City, user.FunctionalArea]
        .join(' ')
        .toLowerCase()
        .includes(q),
    );
  });

  protected readonly formatDate = formatDate;
  protected readonly fullName = fullName;
  protected readonly initials = initials;
  protected readonly whatsappDigits = whatsappDigits;

  protected requiredDocsFor(user: User): number {
    return requiredDocCount(this.catalog(), user);
  }

  protected complete(user: User): boolean {
    return fichaComplete(user, this.requiredDocsFor(user));
  }

  ngOnInit(): void {
    this.route.queryParamMap.subscribe((params) => {
      this.query.set(params.get('q') ?? '');
      if (params.get('nuevo') === '1') {
        this.createOpen.set(true);
      }
    });
    void this.load();
    void this.loadImportStatus();
    void this.loadCatalog();
  }

  protected async loadCatalog(): Promise<void> {
    try {
      this.catalog.set(await SettingsService.Catalog());
    } catch {
      // La tabla seguirá funcionando sin el conteo de documentos.
    }
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    this.error.set('');
    try {
      this.users.set((await UserService.List()) ?? []);
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.loading.set(false);
    }
  }

  protected async loadImportStatus(): Promise<void> {
    try {
      this.importStatus.set(await ImportService.Status());
    } catch {
      // Si falla, el botón de importar solo mostrará el error al abrirse.
    }
  }

  protected onSearch(event: Event): void {
    this.query.set((event.target as HTMLInputElement).value);
  }

  protected openCreate(): void {
    this.createOpen.set(true);
    void this.router.navigate([], { queryParams: { nuevo: 1 }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected closeCreate(): void {
    this.createOpen.set(false);
    void this.router.navigate([], { queryParams: { nuevo: null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected async create(input: UserInput): Promise<void> {
    this.busy.set(true);
    this.error.set('');
    try {
      const result = await UserService.Create(input);
      this.created.set(result);
      this.createOpen.set(false);
      await this.load();
      void this.router.navigate([], { queryParams: { nuevo: null }, queryParamsHandling: 'merge', replaceUrl: true });
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.busy.set(false);
    }
  }

  protected async copyCredentials(): Promise<void> {
    const created = this.created();
    if (!created) return;
    await copyText(credentialsMessage(created.User.Username, created.Password));
    this.copied.set(true);
    setTimeout(() => this.copied.set(false), 1800);
  }

  protected async shareCredentials(): Promise<void> {
    const created = this.created();
    if (!created || !whatsappDigits(created.User.Phone)) return;
    try {
      await shareCredentialsWhatsApp(created.User.Phone, created.User.Username, created.Password);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected closeCreated(): void {
    this.created.set(null);
  }

  protected async exportExcel(): Promise<void> {
    if (this.exportBusy() || !this.users().length) return;
    this.exportBusy.set(true);
    this.error.set('');
    this.exportNotice.set('');
    try {
      const path = await ExportService.ExportEmployeesXLSX();
      if (path) {
        this.exportNotice.set(`Excel guardado en ${path}`);
      }
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.exportBusy.set(false);
    }
  }

  // ---- Importación JSON ----

  protected openImport(): void {
    this.importOpen.set(true);
    this.importError.set('');
    this.importNotice.set('');
    this.importPreview.set(null);
    this.importFileName.set('');
    this.promptCopied.set(false);
    this.importData = '';
  }

  protected closeImport(): void {
    this.importOpen.set(false);
  }

  protected async onFileSelected(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    this.importFileName.set(file.name);
    this.importError.set('');
    this.importPreview.set(null);
    this.importData = '';
    this.importBusy.set(true);
    try {
      const buffer = await file.arrayBuffer();
      const base64 = bytesToBase64(buffer);
      const preview = await ImportService.PreviewJSON(base64);
      this.importData = base64;
      this.importPreview.set(preview);
    } catch (err) {
      this.importError.set(describeError(err));
    } finally {
      this.importBusy.set(false);
    }
  }

  protected async downloadTemplate(): Promise<void> {
    try {
      const response = await fetch('/plantilla-empleados.json');
      if (!response.ok) throw new Error('No se pudo descargar la plantilla');
      const text = await response.text();
      const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
      const link = document.createElement('a');
      link.href = url;
      link.download = 'plantilla-empleados.json';
      document.body.appendChild(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (err) {
      this.importError.set(describeError(err));
    }
  }

  protected async copyImportPrompt(): Promise<void> {
    try {
      const response = await fetch('/prompt-importacion.txt');
      if (!response.ok) throw new Error('No se pudo leer el prompt de importación');
      await copyText(await response.text());
      this.promptCopied.set(true);
      setTimeout(() => this.promptCopied.set(false), 1800);
    } catch (err) {
      this.importError.set(describeError(err));
    }
  }

  protected canImport(): boolean {
    const preview = this.importPreview();
    return !!preview && !preview.AlreadyImported && (preview.Errors?.length ?? 0) === 0 && !!this.importData && !this.importBusy();
  }

  protected async confirmImport(): Promise<void> {
    if (!this.canImport()) return;
    this.importBusy.set(true);
    this.importError.set('');
    try {
      const result = await ImportService.ImportJSON(this.importData);
      this.importOpen.set(false);
      this.importNotice.set(
        `Carga completada: ${result.Employees} empleado(s) y ${result.Dependents} carga(s) familiar(es).`,
      );
      await Promise.all([this.load(), this.loadImportStatus()]);
    } catch (err) {
      this.importError.set(describeError(err));
    } finally {
      this.importBusy.set(false);
    }
  }
}
