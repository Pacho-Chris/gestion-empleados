import { Component, OnInit, computed, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  DashboardService,
  describeError,
  formatDate,
  fullName,
  initials,
  type DashboardArea,
  type DashboardOverview,
} from '../../core/api';

@Component({
  selector: 'app-dashboard',
  imports: [RouterLink],
  templateUrl: './dashboard.html',
  styleUrl: './dashboard.css',
})
export class Dashboard implements OnInit {
  protected readonly overview = signal<DashboardOverview | null>(null);
  protected readonly loading = signal(true);
  protected readonly error = signal('');

  protected readonly areas = computed<DashboardArea[]>(() => this.overview()?.Areas ?? []);
  protected readonly formatDate = formatDate;
  protected readonly fullName = fullName;
  protected readonly initials = initials;

  ngOnInit(): void {
    void this.load();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    this.error.set('');
    try {
      this.overview.set(await DashboardService.Overview());
    } catch (err) {
      this.error.set(describeError(err));
    } finally {
      this.loading.set(false);
    }
  }

  protected periodLabel(period: string | null | undefined): string {
    if (!period) return '';
    const date = new Date(`${period}-01T00:00:00`);
    if (Number.isNaN(date.getTime())) return period;
    return new Intl.DateTimeFormat('es-EC', { month: 'long', year: 'numeric' }).format(date);
  }

  protected percent(part: number, total: number): string {
    if (!total) return '0%';
    return `${Math.round((part * 100) / total)}%`;
  }

  protected percentValue(part: number, total: number): number {
    if (!total) return 0;
    const value = Math.round((part * 100) / total);
    return Math.max(0, Math.min(100, value));
  }

  protected areaName(area: DashboardArea): string {
    return area.Area || 'Sin área';
  }

  protected rolesTotal(ov: DashboardOverview): number {
    return ov.RolesApproved + ov.RolesPending + ov.RolesRejected + ov.RolesMissing;
  }

  protected documentsTotal(ov: DashboardOverview): number {
    return ov.DocumentsApproved + ov.DocumentsPending + ov.DocumentsRejected;
  }
}
