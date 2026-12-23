import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import {
  UserService,
  describeError,
  formatDate,
  fullName,
  initials,
  type PendingEmployee,
  type PendingItem,
  type PendingOverview,
} from '../../core/api';

const NO_AREA = 'Sin área';

type ResponsibilityFilter = 'all' | 'employee' | 'review' | 'complete';
type StatusFilter = 'all' | 'missing' | 'rejected' | 'pending';
type AccessFilter = 'all' | 'with' | 'without';

@Component({
  selector: 'app-pending',
  imports: [RouterLink],
  templateUrl: './pending.html',
  styleUrl: './pending.css',
})
export class Pending implements OnInit {
  private readonly route = inject(ActivatedRoute);

  protected readonly overview = signal<PendingOverview | null>(null);
  protected readonly loading = signal(true);
  protected readonly error = signal('');

  protected readonly query = signal('');
  protected readonly area = signal('');
  protected readonly access = signal<AccessFilter>('all');
  protected readonly statusFilter = signal<StatusFilter>('all');
  protected readonly responsibility = signal<ResponsibilityFilter>('all');

  protected readonly employees = computed<PendingEmployee[]>(() => this.overview()?.Employees ?? []);

  protected readonly areas = computed(() => {
    const names = new Set<string>();
    let hasEmpty = false;
    for (const emp of this.employees()) {
      const name = (emp.FunctionalArea ?? '').trim();
      if (name) {
        names.add(name);
      } else {
        hasEmpty = true;
      }
    }
    const list = Array.from(names).sort((a, b) => a.localeCompare(b));
    if (hasEmpty) list.push(NO_AREA);
    return list;
  });

  protected readonly stats = computed(() => {
    const list = this.employees();
    return {
      total: list.length,
      complete: list.filter((emp) => !(emp.Items?.length)).length,
      employee: list.filter((emp) => this.employeeItems(emp).length > 0).length,
      review: list.filter((emp) => this.reviewItems(emp).length > 0).length,
    };
  });

  protected readonly filtering = computed(
    () =>
      !!this.query().trim() ||
      !!this.area() ||
      this.access() !== 'all' ||
      this.statusFilter() !== 'all' ||
      this.responsibility() !== 'all',
  );

  protected readonly filtered = computed<PendingEmployee[]>(() => {
    const q = this.query().trim().toLowerCase();
    const area = this.area();
    const access = this.access();
    const status = this.statusFilter();
    const responsibility = this.responsibility();

    return this.employees().filter((emp) => {
      const items = emp.Items ?? [];
      if (
        q &&
        ![emp.FullName, emp.Username, emp.CedulaNumber, emp.Position, emp.FunctionalArea]
          .join(' ')
          .toLowerCase()
          .includes(q)
      ) {
        return false;
      }
      if (area) {
        const empArea = (emp.FunctionalArea ?? '').trim();
        if (area === NO_AREA) {
          if (empArea) return false;
        } else if (empArea !== area) {
          return false;
        }
      }
      if (access === 'with' && !emp.PortalAccess) return false;
      if (access === 'without' && emp.PortalAccess) return false;
      if (responsibility === 'complete' && items.length > 0) return false;
      if (responsibility === 'employee' && this.employeeItems(emp).length === 0) return false;
      if (responsibility === 'review' && this.reviewItems(emp).length === 0) return false;
      if (status !== 'all' && !items.some((item) => item.Status === status)) return false;
      return true;
    });
  });

  protected readonly formatDate = formatDate;
  protected readonly fullName = fullName;
  protected readonly initials = initials;

  ngOnInit(): void {
    this.route.queryParamMap.subscribe((params) => {
      const responsibility = params.get('responsabilidad');
      if (responsibility === 'employee' || responsibility === 'review' || responsibility === 'complete' || responsibility === 'all') {
        this.responsibility.set(responsibility);
      } else {
        this.responsibility.set('all');
      }
      this.area.set((params.get('area') ?? '').trim());
    });
    void this.load();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    this.error.set('');
    try {
      this.overview.set(await UserService.PendingOverview());
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.loading.set(false);
    }
  }

  protected employeeItems(emp: PendingEmployee): PendingItem[] {
    return (emp.Items ?? []).filter((item) => item.Status !== 'pending');
  }

  protected reviewItems(emp: PendingEmployee): PendingItem[] {
    return (emp.Items ?? []).filter((item) => item.Status === 'pending');
  }

  protected setResponsibility(value: ResponsibilityFilter): void {
    this.responsibility.set(this.responsibility() === value && value !== 'all' ? 'all' : value);
  }

  protected onQuery(event: Event): void {
    this.query.set((event.target as HTMLInputElement).value);
  }

  protected onArea(event: Event): void {
    this.area.set((event.target as HTMLSelectElement).value);
  }

  protected onAccess(event: Event): void {
    this.access.set((event.target as HTMLSelectElement).value as AccessFilter);
  }

  protected onStatus(event: Event): void {
    this.statusFilter.set((event.target as HTMLSelectElement).value as StatusFilter);
  }

  protected clearFilters(): void {
    this.query.set('');
    this.area.set('');
    this.access.set('all');
    this.statusFilter.set('all');
    this.responsibility.set('all');
  }

  protected statusLabel(status: string): string {
    switch (status) {
      case 'missing':
        return 'Falta';
      case 'rejected':
        return 'Rechazado';
      case 'pending':
        return 'Por revisar';
      default:
        return 'Pendiente';
    }
  }

  protected focusParam(item: PendingItem): string {
    if (item.Kind === 'document') return `doc:${item.Key}:${item.Status}`;
    if (item.Kind === 'dependent') return 'dependent';
    return 'role';
  }

  protected periodLabel(period: string | null | undefined): string {
    if (!period) return '';
    const date = new Date(`${period}-01T00:00:00`);
    if (Number.isNaN(date.getTime())) return period;
    return new Intl.DateTimeFormat('es-EC', { month: 'long', year: 'numeric' }).format(date);
  }
}
