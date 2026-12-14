import { Component, HostListener, OnInit, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { UserForm } from '../../components/user-form/user-form';
import {
  FileService,
  RELATIONSHIPS,
  REVIEW_APPROVED,
  REVIEW_REJECTED,
  SettingsService,
  UserService,
  ageFrom,
  copyText,
  credentialsMessage,
  describeError,
  documentAppliesToUser,
  fichaComplete,
  formatBytes,
  formatDate,
  formatDay,
  fullName,
  initials,
  isPdf,
  openExternal,
  requiredDocCount,
  shareCredentialsWhatsApp,
  tenureFrom,
  whatsappDigits,
  whatsappURL,
  type Catalog,
  type Dependent,
  type DependentInput,
  type DocumentDef,
  type File as UserFile,
  type PortalCredentials,
  type PortalPolicy,
  type ResetPasswordResult,
  type User,
  type UserInput,
} from '../../core/api';

type DocFilter = 'all' | 'pending' | 'rejected' | 'missing' | 'approved';

@Component({
  selector: 'app-user-detail',
  imports: [RouterLink, UserForm, ReactiveFormsModule],
  templateUrl: './user-detail.html',
  styleUrl: './user-detail.css',
})
export class UserDetail implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  protected readonly user = signal<User | null>(null);
  protected readonly dependents = signal<Dependent[]>([]);
  protected readonly documents = signal<UserFile[]>([]);
  protected readonly catalog = signal<Catalog | null>(null);
  protected readonly policy = signal<PortalPolicy | null>(null);
  protected readonly thumbnails = signal<Record<string, string>>({});
  protected readonly viewer = signal<{ label: string; src: string } | null>(null);
  protected readonly documentsOpen = signal(false);
  protected readonly docFilter = signal<DocFilter>('all');
  protected readonly historyOpen = signal<{ label: string; files: UserFile[] } | null>(null);
  protected readonly loading = signal(true);
  protected readonly error = signal('');
  protected readonly notice = signal('');
  protected readonly editing = signal(false);
  protected readonly busy = signal(false);
  protected readonly resetResult = signal<ResetPasswordResult | null>(null);
  protected readonly copied = signal(false);

  protected readonly credentials = signal<PortalCredentials | null>(null);
  protected readonly showPassword = signal(false);
  protected readonly credentialsBusy = signal(false);

  protected readonly dependentOpen = signal(false);
  protected readonly dependentBusy = signal(false);
  protected readonly dependentEditing = signal<Dependent | null>(null);

  protected readonly relationshipOptions = RELATIONSHIPS;

  protected readonly requiredDocs = computed(() => requiredDocCount(this.catalog(), this.user()));
  protected readonly approvedPercent = computed(() => {
    const total = this.requiredDocs();
    const approved = this.user()?.DocsApproved ?? 0;
    if (!total) return 0;
    return Math.max(0, Math.min(100, Math.round((approved / total) * 100)));
  });
  protected readonly complete = computed(() => {
    const user = this.user();
    return user ? fichaComplete(user, this.requiredDocs()) : false;
  });
  protected readonly photoURL = computed(() => {
    const current = this.currentFile('profile_photo');
    return current ? (this.thumbnails()[String(current.ID)] ?? '') : '';
  });

  private readonly catalogDocs = computed(() => {
    const user = this.user();
    return (this.catalog()?.Documents ?? []).filter((doc) => documentAppliesToUser(doc, user));
  });
  protected readonly pendingDocs = computed(() =>
    this.catalogDocs().filter((doc) => !!this.pendingFile(doc.Key)),
  );
  protected readonly rejectedDocs = computed(() =>
    this.catalogDocs().filter(
      (doc) => !this.currentFile(doc.Key) && !this.pendingFile(doc.Key) && !!this.rejectedFile(doc.Key),
    ),
  );
  protected readonly missingDocs = computed(() =>
    this.catalogDocs().filter(
      (doc) =>
        doc.Required &&
        !this.currentFile(doc.Key) &&
        !this.pendingFile(doc.Key) &&
        !this.rejectedFile(doc.Key),
    ),
  );
  protected readonly optionalMissingDocs = computed(() =>
    this.catalogDocs().filter(
      (doc) =>
        !doc.Required &&
        !this.currentFile(doc.Key) &&
        !this.pendingFile(doc.Key) &&
        !this.rejectedFile(doc.Key),
    ),
  );
  protected readonly approvedDocs = computed(() =>
    this.catalogDocs().filter((doc) => !!this.currentFile(doc.Key)),
  );

  protected readonly filterLabel = computed(() => {
    switch (this.docFilter()) {
      case 'pending':
        return 'Por revisar';
      case 'rejected':
        return 'Rechazados';
      case 'missing':
        return 'Faltantes';
      case 'approved':
        return 'Aprobados';
      default:
        return 'Todos';
    }
  });
  protected readonly filterHasDocs = computed(() => {
    switch (this.docFilter()) {
      case 'pending':
        return this.pendingDocs().length > 0;
      case 'rejected':
        return this.rejectedDocs().length > 0;
      case 'missing':
        return this.missingDocs().length > 0 || this.optionalMissingDocs().length > 0;
      case 'approved':
        return this.approvedDocs().length > 0;
      default:
        return true;
    }
  });

  protected readonly formatDate = formatDate;
  protected readonly formatDay = formatDay;
  protected readonly formatBytes = formatBytes;
  protected readonly fullName = fullName;
  protected readonly initials = initials;
  protected readonly isPdf = isPdf;
  protected readonly ageFrom = ageFrom;
  protected readonly tenureFrom = tenureFrom;
  protected readonly whatsappDigits = whatsappDigits;

  protected whatsappLink(value: string | null | undefined): string {
    return whatsappURL(value);
  }

  protected async openWhatsApp(value: string): Promise<void> {
    const url = whatsappURL(value);
    if (!url) return;
    try {
      await openExternal(url);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected readonly dependentForm = new FormGroup({
    FullName: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    Relationship: new FormControl('Hijo/a', { nonNullable: true, validators: [Validators.required] }),
    BirthDate: new FormControl('', { nonNullable: true }),
    DeclaredAge: new FormControl(0, { nonNullable: true }),
    Notes: new FormControl('', { nonNullable: true }),
  });

  private userID = 0;

  ngOnInit(): void {
    this.userID = Number(this.route.snapshot.paramMap.get('id'));
    void this.load();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    this.error.set('');
    try {
      const [user, dependents, documents, catalog, policy] = await Promise.all([
        UserService.Get(this.userID),
        UserService.ListDependents(this.userID),
        FileService.List(this.userID),
        SettingsService.Catalog(),
        SettingsService.GetPortalPolicy(),
      ]);
      this.user.set(user);
      this.dependents.set(dependents ?? []);
      this.documents.set(documents ?? []);
      this.catalog.set(catalog);
      this.policy.set(policy);
      await this.loadThumbnails();
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.loading.set(false);
    }
  }

  private async loadThumbnails(): Promise<void> {
    const entries = await Promise.all(
      this.documents().map(async (file) => {
        if (isPdf(file.Mime)) return null;
        try {
          const dataURL = await FileService.DocDataURLByID(file.ID);
          return [String(file.ID), dataURL] as const;
        } catch {
          return null;
        }
      }),
    );
    const map: Record<string, string> = {};
    for (const entry of entries) {
      if (entry) map[entry[0]] = entry[1];
    }
    this.thumbnails.set(map);
  }

  protected currentFile(key: string): UserFile | undefined {
    return this.documents().find(
      (file) => file.Category === key && file.ReviewStatus === REVIEW_APPROVED && !file.SupersededAt,
    );
  }

  protected pendingFile(key: string): UserFile | undefined {
    return this.documents().find((file) => file.Category === key && file.ReviewStatus === 'pending');
  }

  protected rejectedFile(key: string): UserFile | undefined {
    return this.documents().find((file) => file.Category === key && file.ReviewStatus === REVIEW_REJECTED);
  }

  protected approvedFiles(key: string): UserFile[] {
    return this.documents()
      .filter((file) => file.Category === key && file.ReviewStatus === REVIEW_APPROVED)
      .sort((a, b) => (b.ReviewedAt || b.UploadedAt).localeCompare(a.ReviewedAt || a.UploadedAt));
  }

  protected historyFiles(key: string): UserFile[] {
    return this.approvedFiles(key);
  }

  protected isCurrent(file: UserFile): boolean {
    return file.ReviewStatus === REVIEW_APPROVED && !file.SupersededAt;
  }

  protected docVisible(key: string): boolean {
    return (this.policy()?.VisibleDocs ?? []).includes(key);
  }

  protected docThumb(file: UserFile | undefined): string {
    return file ? (this.thumbnails()[String(file.ID)] ?? '') : '';
  }

  protected async reviewDoc(file: UserFile, status: string): Promise<void> {
    let note = '';
    if (status === REVIEW_REJECTED) {
      const input = prompt('Motivo del rechazo (lo verá el empleado):');
      if (input === null) return;
      note = input.trim();
      if (!note) {
        this.error.set('Indica el motivo del rechazo.');
        return;
      }
    }
    try {
      await FileService.Review(file.ID, status, note);
      await this.reloadDocuments();
      this.notice.set(status === REVIEW_APPROVED ? 'Documento aprobado.' : 'Documento rechazado.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  private async reloadDocuments(): Promise<void> {
    try {
      this.documents.set((await FileService.List(this.userID)) ?? []);
      await this.loadThumbnails();
      this.user.set(await UserService.Get(this.userID));
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async downloadDoc(file: UserFile): Promise<void> {
    try {
      const path = await FileService.Export(file.ID);
      if (path) {
        this.notice.set(`Documento guardado en ${path}`);
      }
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async openViewer(file: UserFile, label: string): Promise<void> {
    const key = String(file.ID);
    let src = this.thumbnails()[key];
    if (!src) {
      try {
        src = await FileService.DocDataURLByID(file.ID);
        this.thumbnails.update((map) => ({ ...map, [key]: src as string }));
      } catch (err) {
        this.error.set(describeError(err));
        return;
      }
    }
    if (!src) return;
    this.viewer.set({ label, src });
  }

  protected closeViewer(): void {
    this.viewer.set(null);
  }

  protected openDocuments(): void {
    this.docFilter.set('all');
    this.documentsOpen.set(true);
  }

  protected closeDocuments(): void {
    this.documentsOpen.set(false);
  }

  protected toggleDocFilter(filter: Exclude<DocFilter, 'all'>): void {
    this.docFilter.set(this.docFilter() === filter ? 'all' : filter);
  }

  protected clearDocFilter(): void {
    this.docFilter.set('all');
  }

  protected openHistory(doc: DocumentDef): void {
    const files = this.historyFiles(doc.Key);
    if (!files.length) return;
    this.historyOpen.set({ label: doc.Label, files });
  }

  protected closeHistory(): void {
    this.historyOpen.set(null);
  }

  protected async requestUpdate(doc: DocumentDef): Promise<void> {
    const note = prompt(
      `Solicitar una nueva versión de “${doc.Label}”.\n\nPuedes dejar una nota para el empleado (opcional):`,
    );
    if (note === null) return;
    try {
      await FileService.RequestUpdate(this.userID, doc.Key, note.trim());
      await this.reloadDocuments();
      this.notice.set('Solicitud de actualización enviada.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async cancelUpdate(doc: DocumentDef): Promise<void> {
    try {
      await FileService.CancelUpdate(this.userID, doc.Key);
      await this.reloadDocuments();
      this.notice.set('Solicitud de actualización cancelada.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    if (this.viewer()) {
      this.closeViewer();
      return;
    }
    if (this.historyOpen()) {
      this.closeHistory();
      return;
    }
    if (this.documentsOpen()) this.closeDocuments();
  }

  protected async openPdf(file: UserFile): Promise<void> {
    try {
      await FileService.OpenDocument(file.ID);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async save(input: UserInput): Promise<void> {
    this.busy.set(true);
    this.error.set('');
    try {
      const updated = await UserService.Update(this.userID, input);
      this.user.set(updated);
      this.editing.set(false);
      this.notice.set('Ficha actualizada.');
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.busy.set(false);
    }
  }

  // ---- acceso al portal ----

  protected async togglePassword(): Promise<void> {
    if (this.showPassword()) {
      this.showPassword.set(false);
      return;
    }
    if (this.credentials()) {
      this.showPassword.set(true);
      return;
    }
    await this.revealPassword();
  }

  protected async revealPassword(): Promise<void> {
    this.credentialsBusy.set(true);
    this.error.set('');
    try {
      const creds = await UserService.RevealPassword(this.userID);
      this.credentials.set(creds);
      this.showPassword.set(true);
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.credentialsBusy.set(false);
    }
  }

  protected async copyAccess(): Promise<void> {
    try {
      let creds = this.credentials();
      if (!creds) {
        creds = await UserService.RevealPassword(this.userID);
        this.credentials.set(creds);
      }
      await copyText(credentialsMessage(creds.Username, creds.Password));
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 1800);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async shareAccess(): Promise<void> {
    const user = this.user();
    if (!user || !whatsappDigits(user.Phone)) return;
    this.credentialsBusy.set(true);
    this.error.set('');
    try {
      let creds = this.credentials();
      if (!creds) {
        creds = await UserService.RevealPassword(this.userID);
        this.credentials.set(creds);
      }
      await shareCredentialsWhatsApp(user.Phone, creds.Username, creds.Password);
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.credentialsBusy.set(false);
    }
  }

  protected maskedPassword(): string {
    return '•'.repeat(12);
  }

  // ---- cargas familiares ----

  protected openDependent(dep?: Dependent): void {
    this.dependentEditing.set(dep ?? null);
    this.dependentForm.reset({
      FullName: dep?.FullName ?? '',
      Relationship: dep?.Relationship ?? RELATIONSHIPS[0],
      BirthDate: dep?.BirthDate ?? '',
      DeclaredAge: dep?.DeclaredAge ?? 0,
      Notes: dep?.Notes ?? '',
    });
    this.dependentOpen.set(true);
  }

  protected closeDependent(): void {
    this.dependentOpen.set(false);
  }

  protected async saveDependent(): Promise<void> {
    if (this.dependentForm.invalid) {
      this.dependentForm.markAllAsTouched();
      return;
    }
    this.dependentBusy.set(true);
    this.error.set('');
    try {
      const input = this.dependentForm.getRawValue() as DependentInput;
      const editing = this.dependentEditing();
      if (editing) {
        await UserService.UpdateDependent(this.userID, editing.ID, input);
        this.notice.set('Carga actualizada.');
      } else {
        await UserService.CreateDependent(this.userID, input);
        this.notice.set('Carga agregada.');
      }
      this.dependentOpen.set(false);
      await this.loadDependents();
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.dependentBusy.set(false);
    }
  }

  protected async deleteDependent(dep: Dependent): Promise<void> {
    if (!confirm(`¿Eliminar la carga “${dep.FullName}”?`)) return;
    try {
      await UserService.DeleteDependent(this.userID, dep.ID);
      await this.loadDependents();
      this.notice.set('Carga eliminada.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async loadDependents(): Promise<void> {
    try {
      this.dependents.set((await UserService.ListDependents(this.userID)) ?? []);
      await this.refreshCounts();
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  private async refreshCounts(): Promise<void> {
    try {
      this.user.set(await UserService.Get(this.userID));
    } catch {
      // La ficha ya está visible; el conteo se actualizará en la próxima carga.
    }
  }

  protected dependentAge(dep: Dependent): number {
    return dep.BirthDate ? ageFrom(dep.BirthDate) : dep.DeclaredAge;
  }

  protected async toggleStatus(): Promise<void> {
    const user = this.user();
    if (!user) return;
    const next = user.Status === 'active' ? 'disabled' : 'active';
    if (next === 'disabled' && !confirm('¿Deshabilitar el acceso al portal de este empleado? Se cerrarán sus sesiones abiertas.')) return;
    try {
      await UserService.SetStatus(user.ID, next);
      await this.load();
      this.notice.set(next === 'active' ? 'Acceso habilitado.' : 'Acceso deshabilitado.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async resetPassword(): Promise<void> {
    try {
      const result = await UserService.ResetPassword(this.userID);
      this.resetResult.set(result);
      this.showPassword.set(false);
      this.credentials.set(null);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async copyReset(): Promise<void> {
    const user = this.user();
    const result = this.resetResult();
    if (!user || !result) return;
    await copyText(credentialsMessage(user.Username, result.Password));
    this.copied.set(true);
    setTimeout(() => this.copied.set(false), 1800);
  }

  protected async shareReset(): Promise<void> {
    const user = this.user();
    const result = this.resetResult();
    if (!user || !result || !whatsappDigits(user.Phone)) return;
    try {
      await shareCredentialsWhatsApp(user.Phone, user.Username, result.Password);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async deleteUser(): Promise<void> {
    const user = this.user();
    if (!user) return;
    if (!confirm(`¿Eliminar a ${user.FullName || user.Username}, sus cargas y todos sus documentos? Esta acción no se puede deshacer.`)) return;
    try {
      await UserService.Delete(user.ID);
      await this.router.navigate(['/usuarios']);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }
}
