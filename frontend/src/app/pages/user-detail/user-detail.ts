import { Component, HostListener, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Events } from '@wailsio/runtime';
import { UserForm } from '../../components/user-form/user-form';
import {
  ExportService,
  FileService,
  RELATIONSHIPS,
  REVIEW_APPROVED,
  REVIEW_REJECTED,
  SettingsService,
  ShareService,
  ShareStateEvent,
  UserService,
  ageFrom,
  bytesToBase64,
  copyText,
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
  sharePortalLinkWhatsApp,
  tenureFrom,
  whatsappDigits,
  whatsappURL,
  type Catalog,
  type Dependent,
  type DependentDocument,
  type DependentInput,
  type DocumentDef,
  type EmployeeRole,
  type File as UserFile,
  type PortalLink,
  type ShareState,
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
export class UserDetail implements OnInit, OnDestroy {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  protected readonly user = signal<User | null>(null);
  protected readonly dependents = signal<Dependent[]>([]);
  protected readonly roles = signal<EmployeeRole[]>([]);
  protected readonly documents = signal<UserFile[]>([]);
  protected readonly catalog = signal<Catalog | null>(null);
  protected readonly thumbnails = signal<Record<string, string>>({});
  protected readonly viewer = signal<{ label: string; src: string } | null>(null);
  protected readonly documentsOpen = signal(false);
  protected readonly rolesOpen = signal(false);
  protected readonly docFilter = signal<DocFilter>('all');
  protected readonly historyOpen = signal<{ label: string; files: UserFile[] } | null>(null);
  protected readonly loading = signal(true);
  protected readonly error = signal('');
  protected readonly notice = signal('');
  protected readonly docUploadBusy = signal('');
  protected readonly docUploadError = signal('');
  protected readonly docUploadNotice = signal('');
  protected readonly roleUploadMonth = signal(new Date().getMonth() + 1);
  protected readonly roleUploadYear = signal(new Date().getFullYear());
  protected readonly roleUploadMonths = [
    'Enero', 'Febrero', 'Marzo', 'Abril', 'Mayo', 'Junio',
    'Julio', 'Agosto', 'Septiembre', 'Octubre', 'Noviembre', 'Diciembre',
  ].map((label, index) => ({ value: index + 1, label }));
  protected readonly roleUploadYears = (() => {
    const current = new Date().getFullYear();
    return Array.from({ length: 6 }, (_, index) => current - index);
  })();
  protected readonly roleUploadBusy = signal(false);
  protected readonly roleUploadError = signal('');
  protected readonly roleUploadNotice = signal('');
  protected readonly editing = signal(false);
  protected readonly busy = signal(false);
  protected readonly fichaBusy = signal(false);
  protected readonly statusBusy = signal(false);

  protected readonly linkModalOpen = signal(false);
  protected readonly linkLoading = signal(false);
  protected readonly linkError = signal('');
  protected readonly linkNotice = signal('');
  protected readonly linkBusy = signal(false);
  protected readonly linkCopied = signal(false);
  protected readonly portalLink = signal<PortalLink | null>(null);
  protected readonly shareState = signal<ShareState | null>(null);

  protected readonly dependentOpen = signal(false);
  protected readonly dependentBusy = signal(false);
  protected readonly dependentEditing = signal<Dependent | null>(null);
  protected readonly dependentDocType = signal('cedula');
  protected readonly dependentFileName = signal('');
  protected readonly dependentFileMime = signal('');
  protected readonly dependentFileData = signal('');
  protected readonly dependentFilePreview = signal('');
  protected readonly dependentBackFileName = signal('');
  protected readonly dependentBackFileMime = signal('');
  protected readonly dependentBackFileData = signal('');
  protected readonly dependentBackFilePreview = signal('');
  protected readonly dependentFileError = signal('');

  protected readonly relationshipOptions = RELATIONSHIPS;
  protected readonly dependentDocTypes = [
    { value: 'cedula', label: 'Cédula' },
    { value: 'birth_certificate', label: 'Acta de nacimiento' },
  ] as const;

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
  private stopShareEvents?: () => void;

  ngOnInit(): void {
    this.userID = Number(this.route.snapshot.paramMap.get('id'));
    void this.load().then(() => this.applyFocus());
  }

  ngOnDestroy(): void {
    this.unsubscribeShareEvents();
  }

  // Deep links from the "quién debe qué" view open the relevant block.
  private applyFocus(): void {
    const focus = this.route.snapshot.queryParamMap.get('focus');
    if (!focus) return;
    if (focus.startsWith('doc:')) {
      const [, key, status] = focus.split(':');
      const doc = (this.catalog()?.Documents ?? []).find((item) => item.Key === key);
      if (!doc) return;
      this.openDocuments();
      if (status === 'pending' || status === 'rejected' || status === 'missing') {
        this.docFilter.set(status);
      }
      return;
    }
    if (focus === 'dependent') {
      setTimeout(() => {
        document.getElementById('cargas')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      });
      return;
    }
    if (focus === 'role') {
      this.openRoles();
    }
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    this.error.set('');
    try {
      const [user, dependents, roles, documents, catalog] = await Promise.all([
        UserService.Get(this.userID),
        UserService.ListDependents(this.userID),
        UserService.ListRoles(this.userID),
        FileService.List(this.userID),
        SettingsService.Catalog(),
      ]);
      this.user.set(user);
      this.dependents.set(dependents ?? []);
      this.roles.set(roles ?? []);
      this.documents.set(documents ?? []);
      this.catalog.set(catalog);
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
    this.docUploadError.set('');
    this.docUploadNotice.set('');
    this.documentsOpen.set(true);
  }

  protected closeDocuments(): void {
    this.documentsOpen.set(false);
    this.docUploadError.set('');
    this.docUploadNotice.set('');
  }

  protected async onDocFileSelected(event: Event, doc: DocumentDef): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    this.docUploadError.set('');
    this.docUploadNotice.set('');
    const allowed = doc.MimeTypes ?? [];
    if (file.type && allowed.length && !allowed.includes(file.type)) {
      this.docUploadError.set(`Formato no admitido para ${doc.Label}.`);
      return;
    }
    if (doc.MaxSize && file.size > doc.MaxSize) {
      this.docUploadError.set(`El archivo supera el máximo de ${Math.round(doc.MaxSize / (1024 * 1024))} MB.`);
      return;
    }
    this.docUploadBusy.set(doc.Key);
    try {
      const data = bytesToBase64(await file.arrayBuffer());
      await FileService.UploadDocument(this.userID, doc.Key, file.name, data);
      await this.reloadDocuments();
      this.docUploadNotice.set(`${doc.Label} cargado y aprobado.`);
    } catch (err) {
      this.docUploadError.set(describeError(err));
    } finally {
      this.docUploadBusy.set('');
    }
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
    if (this.rolesOpen()) {
      this.closeRoles();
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

  protected async generateFichaPDF(): Promise<void> {
    if (this.fichaBusy()) return;
    this.fichaBusy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const path = await ExportService.ExportFichaPDF(this.userID);
      if (path) {
        this.notice.set(`Ficha PDF guardada en ${path}`);
      }
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.fichaBusy.set(false);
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

  // ---- cargas familiares ----

  protected primaryDependentDoc(dep: Dependent): DependentDocument | null {
    return dep.PendingDocument ?? dep.Document ?? dep.RejectedDocument ?? null;
  }

  protected dependentDocLabel(type: string | null | undefined): string {
    if (type === 'birth_certificate') return 'Acta de nacimiento';
    if (type === 'cedula') return 'Cédula';
    return 'Documento';
  }

  protected dependentReviewLabel(status: string | null | undefined): string {
    if (status === REVIEW_APPROVED) return 'Aprobado';
    if (status === REVIEW_REJECTED) return 'Rechazado';
    if (status === 'pending') return 'Por revisar';
    return 'Pendiente';
  }

  protected dependentReviewBadge(status: string | null | undefined): string {
    if (status === REVIEW_APPROVED) return 'green';
    if (status === REVIEW_REJECTED) return 'red';
    if (status === 'pending') return 'ochre';
    return 'gray';
  }

  private clearDependentFile(): void {
    this.dependentFileName.set('');
    this.dependentFileMime.set('');
    this.dependentFileData.set('');
    this.dependentFilePreview.set('');
    this.dependentBackFileName.set('');
    this.dependentBackFileMime.set('');
    this.dependentBackFileData.set('');
    this.dependentBackFilePreview.set('');
    this.dependentFileError.set('');
  }

  protected openDependent(dep?: Dependent): void {
    this.dependentEditing.set(dep ?? null);
    this.dependentForm.reset({
      FullName: dep?.FullName ?? '',
      Relationship: dep?.Relationship ?? RELATIONSHIPS[0],
      BirthDate: dep?.BirthDate ?? '',
      DeclaredAge: dep?.DeclaredAge ?? 0,
      Notes: dep?.Notes ?? '',
    });
    const existing = dep ? this.primaryDependentDoc(dep) : null;
    this.dependentDocType.set(existing?.Type || 'cedula');
    this.clearDependentFile();
    this.dependentOpen.set(true);
  }

  protected closeDependent(): void {
    this.dependentOpen.set(false);
    this.clearDependentFile();
  }

  protected onDependentDocType(event: Event): void {
    this.dependentDocType.set((event.target as HTMLSelectElement).value);
  }

  protected async onDependentFileSelected(event: Event, side: 'front' | 'back' = 'front'): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    const setFile = (
      name: string,
      mime: string,
      data: string,
      preview: string,
    ): void => {
      if (side === 'back') {
        this.dependentBackFileName.set(name);
        this.dependentBackFileMime.set(mime);
        this.dependentBackFileData.set(data);
        this.dependentBackFilePreview.set(preview);
      } else {
        this.dependentFileName.set(name);
        this.dependentFileMime.set(mime);
        this.dependentFileData.set(data);
        this.dependentFilePreview.set(preview);
      }
    };
    if (!file) {
      setFile('', '', '', '');
      return;
    }
    this.dependentFileError.set('');
    const allowed = ['application/pdf', 'image/jpeg', 'image/png', 'image/webp'];
    if (!allowed.includes(file.type)) {
      setFile('', '', '', '');
      this.dependentFileError.set('Usa un archivo PDF, JPG, PNG o WebP.');
      input.value = '';
      return;
    }
    if (file.size > 15 * 1024 * 1024) {
      setFile('', '', '', '');
      this.dependentFileError.set('El archivo supera el máximo de 15 MB.');
      input.value = '';
      return;
    }
    try {
      const data = bytesToBase64(await file.arrayBuffer());
      setFile(file.name, file.type, data, file.type.startsWith('image/') ? `data:${file.type};base64,${data}` : '');
    } catch {
      setFile('', '', '', '');
      this.dependentFileError.set('No se pudo leer el archivo.');
    }
  }

  protected async saveDependent(): Promise<void> {
    if (this.dependentForm.invalid) {
      this.dependentForm.markAllAsTouched();
      return;
    }
    const editing = this.dependentEditing();
    const existingDoc = editing ? this.primaryDependentDoc(editing) : null;
    const docType = this.dependentDocType();
    const hasFront = !!this.dependentFileData();
    const hasBack = !!this.dependentBackFileData();
    const hasAnyFile = hasFront || hasBack;
    const needsDoc =
      !editing ||
      (existingDoc
        ? existingDoc.Type !== docType || hasAnyFile || (docType === 'cedula' && !existingDoc.HasBack)
        : hasAnyFile);
    if (needsDoc) {
      if (docType === 'cedula') {
        if (!hasFront || !hasBack) {
          this.dependentFileError.set('Adjunta el anverso y el reverso de la cédula de la carga.');
          return;
        }
      } else if (!hasFront) {
        this.dependentFileError.set('Adjunta el acta de nacimiento de la carga.');
        return;
      }
    }
    this.dependentBusy.set(true);
    this.error.set('');
    this.dependentFileError.set('');
    try {
      const input: DependentInput = {
        ...this.dependentForm.getRawValue(),
        DocumentType: docType,
        DocumentName: this.dependentFileName(),
        DocumentMime: this.dependentFileMime(),
        DocumentDataBase64: this.dependentFileData(),
        DocumentBackName: docType === 'cedula' ? this.dependentBackFileName() : '',
        DocumentBackMime: docType === 'cedula' ? this.dependentBackFileMime() : '',
        DocumentBackDataBase64: docType === 'cedula' ? this.dependentBackFileData() : '',
      };
      if (editing) {
        await UserService.UpdateDependent(this.userID, editing.ID, input);
        this.notice.set('Carga actualizada.');
      } else {
        await UserService.CreateDependent(this.userID, input);
        this.notice.set('Carga agregada.');
      }
      this.dependentOpen.set(false);
      this.clearDependentFile();
      await this.loadDependents();
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.dependentBusy.set(false);
    }
  }

  protected async reviewDependentDocument(doc: DependentDocument, status: string): Promise<void> {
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
      await UserService.ReviewDependentDocument(doc.ID, status, note);
      await this.loadDependents();
      this.notice.set(status === REVIEW_APPROVED ? 'Documento de la carga aprobado.' : 'Documento de la carga rechazado.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async viewDependentDocument(doc: DependentDocument, side: 'front' | 'back' = 'front'): Promise<void> {
    try {
      const mime = side === 'back' ? doc.BackMime : doc.Mime;
      const name = side === 'back' ? doc.BackOriginalName : doc.OriginalName;
      const suffix = doc.Type === 'cedula' ? (side === 'back' ? ' · reverso' : ' · anverso') : '';
      if (mime.startsWith('image/')) {
        const src = await UserService.DependentDocDataURL(doc.ID, side);
        this.viewer.set({ label: `${this.dependentDocLabel(doc.Type)}${suffix} · ${name}`, src });
        return;
      }
      await UserService.OpenDependentDocument(doc.ID, side);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async downloadDependentDocument(doc: DependentDocument, side: 'front' | 'back' = 'front'): Promise<void> {
    try {
      const path = await UserService.ExportDependentDocument(doc.ID, side);
      if (path) this.notice.set(`Documento guardado en ${path}`);
    } catch (err) {
      this.error.set(describeError(err));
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

  // ---- roles mensuales ----

  protected openRoles(): void {
    this.roleUploadError.set('');
    this.roleUploadNotice.set('');
    this.rolesOpen.set(true);
  }

  protected closeRoles(): void {
    this.rolesOpen.set(false);
    this.roleUploadError.set('');
    this.roleUploadNotice.set('');
  }

  protected onRoleMonthChange(event: Event): void {
    this.roleUploadMonth.set(Number((event.target as HTMLSelectElement).value));
  }

  protected onRoleYearChange(event: Event): void {
    this.roleUploadYear.set(Number((event.target as HTMLSelectElement).value));
  }

  protected async onRoleFileSelected(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    this.roleUploadError.set('');
    this.roleUploadNotice.set('');
    const month = this.roleUploadMonth();
    const year = this.roleUploadYear();
    if (!month || !year) {
      this.roleUploadError.set('Selecciona un mes válido.');
      return;
    }
    const period = `${year}-${String(month).padStart(2, '0')}`;
    const allowed = ['application/pdf', 'image/jpeg', 'image/png', 'image/webp'];
    if (file.type && !allowed.includes(file.type)) {
      this.roleUploadError.set('Formato no admitido: usa PDF, JPG, PNG o WebP.');
      return;
    }
    if (file.size > 15 * 1024 * 1024) {
      this.roleUploadError.set('El archivo supera el máximo de 15 MB.');
      return;
    }
    this.roleUploadBusy.set(true);
    try {
      const data = bytesToBase64(await file.arrayBuffer());
      const role = await UserService.UploadRole(this.userID, period, file.name, data);
      await this.loadRoles();
      this.roleUploadNotice.set(
        `Rol de ${this.rolePeriodLabel(role.Period)} cargado, aprobado y bloqueado.`,
      );
    } catch (err) {
      this.roleUploadError.set(describeError(err));
    } finally {
      this.roleUploadBusy.set(false);
    }
  }

  protected rolePeriodLabel(period: string): string {
    const [year, month] = period.split('-').map(Number);
    if (!year || !month) return period;
    const label = new Intl.DateTimeFormat('es-EC', { month: 'long', year: 'numeric' }).format(
      new Date(year, month - 1, 1),
    );
    return label.charAt(0).toUpperCase() + label.slice(1);
  }

  private async loadRoles(): Promise<void> {
    try {
      this.roles.set((await UserService.ListRoles(this.userID)) ?? []);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async reviewRole(role: EmployeeRole, status: string): Promise<void> {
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
      await UserService.ReviewRole(role.ID, status, note);
      await this.loadRoles();
      this.notice.set(status === REVIEW_APPROVED ? 'Rol aprobado.' : 'Rol rechazado.');
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async viewRole(role: EmployeeRole): Promise<void> {
    try {
      if (role.Mime.startsWith('image/')) {
        const src = await UserService.RoleDocDataURL(role.ID);
        this.viewer.set({
          label: `Rol de ${this.rolePeriodLabel(role.Period)} · ${role.OriginalName}`,
          src,
        });
        return;
      }
      await UserService.OpenRoleDocument(role.ID);
    } catch (err) {
      this.error.set(describeError(err));
    }
  }

  protected async downloadRole(role: EmployeeRole): Promise<void> {
    try {
      const path = await UserService.ExportRoleDocument(role.ID);
      if (path) this.notice.set(`Rol guardado en ${path}`);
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
    this.statusBusy.set(true);
    this.linkError.set('');
    this.linkNotice.set('');
    try {
      await UserService.SetStatus(user.ID, next);
      const updated = await UserService.Get(user.ID);
      this.user.set(updated);
      const message = next === 'active' ? 'Acceso habilitado.' : 'Acceso deshabilitado.';
      this.notice.set(message);
      if (this.linkModalOpen()) {
        this.linkNotice.set(message);
        this.portalLink.update((link) => (link ? { ...link, Status: updated.Status } : link));
      }
    } catch (err) {
      const message = describeError(err);
      this.error.set(message);
      if (this.linkModalOpen()) {
        this.linkError.set(message);
      }
    } finally {
      this.statusBusy.set(false);
    }
  }

  // ---- enlace del portal ----

  protected openPortalLink(): void {
    this.linkModalOpen.set(true);
    this.linkError.set('');
    this.linkNotice.set('');
    this.linkCopied.set(false);
    this.subscribeShareEvents();
    void this.loadPortalLink();
  }

  protected closePortalLink(): void {
    this.linkModalOpen.set(false);
    this.unsubscribeShareEvents();
  }

  private subscribeShareEvents(): void {
    if (this.stopShareEvents) return;
    this.stopShareEvents = Events.On(ShareStateEvent, (event) => {
      this.shareState.set(event.data);
      if (event.data?.Active && this.linkModalOpen()) {
        void this.loadPortalLink();
      }
    });
  }

  private unsubscribeShareEvents(): void {
    this.stopShareEvents?.();
    this.stopShareEvents = undefined;
  }

  protected async loadPortalLink(): Promise<void> {
    this.linkLoading.set(true);
    this.linkError.set('');
    try {
      const [state, links] = await Promise.all([ShareService.State(), ShareService.Links()]);
      this.shareState.set(state);
      const link = (links ?? []).find((item) => item.UserID === this.userID) ?? null;
      this.portalLink.set(link);
    } catch (err) {
      this.linkError.set(describeError(err));
    } finally {
      this.linkLoading.set(false);
    }
  }

  protected linkIsActive(): boolean {
    return this.shareState()?.Active === true;
  }

  protected linkIsConnecting(): boolean {
    return this.shareState()?.Connecting === true;
  }

  protected linkModeLabel(): string {
    return this.shareState()?.Mode === 'named' ? 'Túnel nombrado' : 'Enlace rápido';
  }

  protected canSharePortalLink(): boolean {
    const link = this.portalLink();
    return !!link?.URL && !!whatsappDigits(link.Phone);
  }

  protected async copyPortalLink(): Promise<void> {
    const link = this.portalLink();
    if (!link?.URL) return;
    this.linkError.set('');
    try {
      await copyText(link.URL);
      this.linkCopied.set(true);
      setTimeout(() => this.linkCopied.set(false), 1800);
    } catch (err) {
      this.linkError.set(describeError(err));
    }
  }

  protected async sharePortalLink(): Promise<void> {
    const link = this.portalLink();
    if (!link?.URL || !whatsappDigits(link.Phone)) return;
    this.linkError.set('');
    try {
      await sharePortalLinkWhatsApp(link.Phone, link.FullName || link.Username, link.URL);
    } catch (err) {
      this.linkError.set(describeError(err));
    }
  }

  protected async regeneratePortalLink(): Promise<void> {
    const link = this.portalLink();
    if (!link || !this.linkIsActive()) return;
    const name = link.FullName || link.Username || this.user()?.Username || 'este empleado';
    if (!confirm(`¿Regenerar el enlace de ${name}? El enlace anterior dejará de funcionar y se cerrará su sesión abierta.`)) return;
    this.linkBusy.set(true);
    this.linkError.set('');
    this.linkNotice.set('');
    this.linkCopied.set(false);
    try {
      const updated = await ShareService.RegenerateLink(link.UserID);
      this.portalLink.set(updated);
      this.linkNotice.set('Enlace regenerado. El anterior ya no funciona; comparte el nuevo.');
    } catch (err) {
      this.linkError.set(describeError(err));
    } finally {
      this.linkBusy.set(false);
    }
  }

  protected goToShare(): void {
    this.closePortalLink();
    void this.router.navigate(['/compartir']);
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
