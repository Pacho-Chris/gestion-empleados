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
  describeError,
  fichaComplete,
  formatDate,
  fullName,
  initials,
  requiredDocCount,
  type Catalog,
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
  protected readonly incompleteOnly = signal(false);
  protected readonly createOpen = signal(false);
  protected readonly busy = signal(false);
  protected readonly notice = signal('');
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
    const incomplete = this.incompleteOnly();
    return this.users().filter((user) => {
      if (incomplete && this.complete(user)) return false;
      if (!q) return true;
      return [user.Username, user.FullName, user.Email, user.PersonalEmail, user.CedulaNumber, user.PassportNumber, user.Position, user.City, user.FunctionalArea]
        .join(' ')
        .toLowerCase()
        .includes(q);
    });
  });

  protected readonly formatDate = formatDate;
  protected readonly fullName = fullName;
  protected readonly initials = initials;

  protected requiredDocsFor(user: User): number {
    return requiredDocCount(this.catalog(), user);
  }

  protected complete(user: User): boolean {
    return fichaComplete(user, this.requiredDocsFor(user));
  }

  ngOnInit(): void {
    this.route.queryParamMap.subscribe((params) => {
      this.query.set(params.get('q') ?? '');
      this.incompleteOnly.set(params.get('filtro') === 'incompletas');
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

  protected clearIncompleteFilter(): void {
    void this.router.navigate([], {
      queryParams: { filtro: null },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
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
    this.notice.set('');
    try {
      const user = await UserService.Create(input);
      this.createOpen.set(false);
      this.notice.set(`Empleado creado: ${user.FullName || user.Username}. Abre su ficha y pulsa el botón Portal para copiar o compartir su enlace.`);
      await this.load();
      void this.router.navigate([], { queryParams: { nuevo: null }, queryParamsHandling: 'merge', replaceUrl: true });
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.busy.set(false);
    }
  }

  protected async exportExcel(): Promise<void> {
    if (this.exportBusy() || !this.users().length) return;
    this.exportBusy.set(true);
    this.error.set('');
    this.exportNotice.set('');
    try {
      const path = await ExportService.ExportAll();
      if (path) {
        this.exportNotice.set(`Carpeta exportada en ${path}`);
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
