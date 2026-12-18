import { Browser, Clipboard } from '@wailsio/runtime';
import type { Catalog, DocumentDef, User } from '../../../bindings/github.com/Pacho-Chris/gestion-empleados/internal/model/models';

export {
  BackupService,
  DashboardService,
  ExportService,
  FileService,
  ImportService,
  NotificationService,
  SettingsService,
  ShareService,
  TunnelService,
  UpdaterService,
  UserService,
  type UserInput
} from '../../../bindings/github.com/Pacho-Chris/gestion-empleados/internal/service/index';

export type {
  BackupInfo,
  Catalog,
  DashboardArea,
  DashboardOverview,
  Dependent,
  DependentDocument,
  DependentInput,
  DocumentDef,
  EmployeeRole,
  FieldDef,
  File,
  ImportIssue,
  ImportPreview,
  ImportResult,
  ImportRowPreview,
  ImportStatus,
  IntegrityReport,
  Notification,
  PendingEmployee,
  PendingItem,
  PendingOverview,
  PortalLink,
  PortalPolicy,
  RestoreResult,
  ShareState,
  TunnelBinaryStatus,
  TunnelConfigInput,
  TunnelSettings,
  User
} from '../../../bindings/github.com/Pacho-Chris/gestion-empleados/internal/model/models';

export { CaptureMode } from '../../../bindings/github.com/Pacho-Chris/gestion-empleados/internal/model/models';

export { ShareState as ShareStateEvent } from "../../../bindings/events"

export const RELATIONSHIPS = ['Hijo/a', 'Cónyuge/Pareja', 'Padre/Madre', 'Otro'];
export const REVIEW_PENDING = 'pending';
export const REVIEW_APPROVED = 'approved';
export const REVIEW_REJECTED = 'rejected';

export function formatBytes(n: number): string {
  if (!n) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = n;
  let i = 0;
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024;
    i++;
  }
  return `${value.toFixed(value >= 10 || i === 0 ? 0 : 1)} ${units[i]}`;
}

export function formatDate(value: string | null | undefined): string {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat('es-EC', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
}

export function formatDay(value: string | null | undefined): string {
  if (!value) return '—';
  const date = new Date(`${value}T00:00:00`);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat('es-EC', { day: '2-digit', month: 'short', year: 'numeric' }).format(date);
}

/** Age in whole years from an ISO date (YYYY-MM-DD). */
export function ageFrom(value: string | null | undefined, fallback = 0): number {
  if (!value) return fallback;
  const birth = new Date(`${value}T00:00:00`);
  if (Number.isNaN(birth.getTime())) return fallback;
  const now = new Date();
  let age = now.getFullYear() - birth.getFullYear();
  const month = now.getMonth() - birth.getMonth();
  if (month < 0 || (month === 0 && now.getDate() < birth.getDate())) {
    age--;
  }
  return age < 0 ? 0 : age;
}

/** "3 años 1 mes" from an ISO hire date. */
export function tenureFrom(value: string | null | undefined): string {
  if (!value) return '';
  const start = new Date(`${value}T00:00:00`);
  if (Number.isNaN(start.getTime())) return '';
  const now = new Date();
  let months = (now.getFullYear() - start.getFullYear()) * 12 + (now.getMonth() - start.getMonth());
  if (now.getDate() < start.getDate()) months--;
  if (months < 0) months = 0;
  const years = Math.floor(months / 12);
  const rest = months % 12;
  const yearText = years === 1 ? '1 año' : `${years} años`;
  if (years === 0) return rest === 1 ? '1 mes' : `${rest} meses`;
  if (rest === 0) return yearText;
  return `${yearText} ${rest === 1 ? '1 mes' : `${rest} meses`}`;
}

export function initials(fullName: string, username: string): string {
  const words = (fullName || '').trim().split(/\s+/).filter(Boolean);
  if (words.length >= 2) {
    return `${words[0].charAt(0)}${words[1].charAt(0)}`.toUpperCase();
  }
  if (words.length === 1) {
    return words[0].slice(0, 2).toUpperCase();
  }
  return (username || '?').slice(0, 2).toUpperCase();
}

export function fullName(name: string, username: string): string {
  return (name || '').trim() || username;
}

export function isSingleMaritalStatus(value: string | null | undefined): boolean {
  const normalized = (value ?? '').trim().toUpperCase().replace(/\s+/g, '');
  return ['SOLTERO', 'SOLTERA', 'SOLTERO/A', 'SOLTERA/O'].includes(normalized);
}

export function documentAppliesToUser(
  doc: Pick<DocumentDef, 'ExemptIfSingle'>,
  user: Pick<User, 'MaritalStatus'> | null | undefined,
): boolean {
  return !(doc.ExemptIfSingle && isSingleMaritalStatus(user?.MaritalStatus));
}

/** Number of required documents that apply to the given employee. */
export function requiredDocCount(
  catalog: Catalog | null | undefined,
  user?: Pick<User, 'MaritalStatus'> | null,
): number {
  return (catalog?.Documents ?? []).filter(
    (doc) => doc.Required && (!doc.ExemptIfSingle || !isSingleMaritalStatus(user?.MaritalStatus)),
  ).length;
}

/** A ficha is complete when both numbers and every required document are approved. */
export function fichaComplete(user: User, requiredDocs: number): boolean {
  return !!user.CedulaNumber && !!user.PassportNumber && requiredDocs > 0 && user.DocsApproved >= requiredDocs;
}

export function isPdf(mime: string | null | undefined): boolean {
  return (mime ?? '').toLowerCase() === 'application/pdf';
}

export function bytesToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let binary = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

export async function copyText(value: string): Promise<void> {
  try {
    await Clipboard.SetText(value);

  } catch {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value);
      return;
    }
    throw new Error('No se pudo copiar al portapapeles');
  }
}

export function describeError(err: unknown): string {
  const text = err instanceof Error ? err.message : String(err ?? '');
  return text.replace(/^Error:\s*/, '') || 'Ha ocurrido un error inesperado.';
}

/**
 * Converts a phone number stored as free text into the international digits
 * required by wa.me. Ecuador (+593) is assumed for local formats.
 */
export function whatsappDigits(value: string | null | undefined): string {
  const raw = (value ?? '').trim();
  if (!raw) return '';
  const hasPlus = raw.startsWith('+');
  let digits = raw.replace(/\D/g, '');
  if (!digits) return '';
  if (hasPlus) {
    digits = digits.replace(/^00/, '');
  } else if (digits.startsWith('00')) {
    digits = digits.slice(2);
  } else if (digits.startsWith('0')) {
    digits = `593${digits.slice(1)}`;
  } else if (/^9\d{8}$/.test(digits)) {
    digits = `593${digits}`;
  }
  return digits.length >= 8 ? digits : '';
}

export function whatsappURL(value: string | null | undefined, text = ''): string {
  const digits = whatsappDigits(value);
  if (!digits) return '';
  const query = text ? `?text=${encodeURIComponent(text)}` : '';
  return `https://wa.me/${digits}${query}`;
}

export function portalLinkMessage(name: string, link: string): string {
  const label = name.trim();
  return `Acceso al portal del empleado${label ? `\nEmpleado: ${label}` : ''}\n${link}\n\nGuarda este enlace: es personal y solo funciona mientras el administrador comparte el portal.`;
}

export async function openExternal(url: string): Promise<void> {
  try {
    await Browser.OpenURL(url);
  } catch {
    window.open(url, '_blank', 'noopener,noreferrer');
  }
}

export async function sharePortalLinkWhatsApp(
  phone: string | null | undefined,
  name: string,
  link: string,
): Promise<boolean> {
  const url = whatsappURL(phone, portalLinkMessage(name, link));
  if (!url) return false;
  await openExternal(url);
  return true;
}
