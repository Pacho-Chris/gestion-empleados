import { DOCUMENT } from '@angular/common';
import { Component, ElementRef, effect, inject, viewChild } from '@angular/core';
import { CaptureMode, type DocumentDef } from '../../core/api';
import { DocumentsReference } from '../../core/documents-reference';

@Component({
  selector: 'app-documents-reference-modal',
  templateUrl: './documents-reference-modal.html',
  styleUrl: './documents-reference-modal.css',
  host: {
    '(document:keydown)': 'onKeydown($event)',
  },
})
export class DocumentsReferenceModal {
  protected readonly reference = inject(DocumentsReference);
  private readonly doc = inject(DOCUMENT);
  private readonly dialog = viewChild<ElementRef<HTMLElement>>('dialog');
  private readonly closeButton = viewChild<ElementRef<HTMLButtonElement>>('closeButton');
  private previousFocus: HTMLElement | null = null;

  constructor() {
    effect(() => {
      if (this.reference.modalOpen()) {
        const active = this.doc.activeElement;
        this.previousFocus = active instanceof HTMLElement ? active : null;
        return;
      }
      const target = this.previousFocus;
      this.previousFocus = null;
      if (target?.isConnected) queueMicrotask(() => target.focus());
    });

    effect(() => {
      if (this.reference.modalOpen()) {
        this.closeButton()?.nativeElement.focus();
      }
    });
  }

  protected close(): void {
    this.reference.close();
  }

  protected retry(): void {
    void this.reference.reload();
  }

  protected requirementLabel(doc: DocumentDef): string {
    if (!doc.Required) return 'Opcional';
    return doc.ExemptIfSingle ? 'Obligatorio si no es soltero' : 'Obligatorio';
  }

  protected methodLabel(doc: DocumentDef): string {
    if (doc.Capture === CaptureMode.CaptureFile) return 'Solo archivo PDF';
    if (doc.Capture === CaptureMode.CaptureFace) return 'Solo cámara del dispositivo';
    if ((doc.Accept ?? '').includes('.pdf')) return 'Cámara o archivo escaneado (PDF o imagen)';
    return 'Cámara o archivo de imagen';
  }

  protected onKeydown(event: KeyboardEvent): void {
    if (!this.reference.modalOpen()) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      this.close();
      return;
    }
    if (event.key !== 'Tab') return;
    const dialog = this.dialog()?.nativeElement;
    if (!dialog) return;
    const focusable = Array.from(
      dialog.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
      ),
    );
    if (!focusable.length) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && this.doc.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && this.doc.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }
}
