import {
  portalLinkMessage,
  isSingleMaritalStatus,
  requiredDocCount,
  whatsappDigits,
  whatsappURL,
  type Catalog,
} from './api';

describe('whatsappDigits', () => {
  it('converts Ecuadorian local mobile numbers', () => {
    expect(whatsappDigits('0999999999')).toBe('593999999999');
    expect(whatsappDigits('999999999')).toBe('593999999999');
    expect(whatsappDigits('+593 99 999 9999')).toBe('593999999999');
    expect(whatsappDigits('00593 99 999 9999')).toBe('593999999999');
  });

  it('keeps already-international numbers', () => {
    expect(whatsappDigits('593999999999')).toBe('593999999999');
    expect(whatsappDigits('+1 (555) 123-4567')).toBe('15551234567');
  });

  it('returns empty for missing or too-short values', () => {
    expect(whatsappDigits('')).toBe('');
    expect(whatsappDigits(null)).toBe('');
    expect(whatsappDigits('12345')).toBe('');
    expect(whatsappDigits('---')).toBe('');
  });
});

describe('whatsappURL', () => {
  it('builds a wa.me link with encoded text', () => {
    const message = portalLinkMessage('Juan Pérez', 'https://portal.example.com/portal/abc');
    const url = whatsappURL('0999999999', message);
    expect(url).toBe(
      `https://wa.me/593999999999?text=${encodeURIComponent('Acceso al portal del empleado\nEmpleado: Juan Pérez\nhttps://portal.example.com/portal/abc\n\nGuarda este enlace: es personal y solo funciona mientras el administrador comparte el portal.')}`,
    );
  });

  it('returns empty when the number is not usable', () => {
    expect(whatsappURL('123')).toBe('');
  });
});

describe('isSingleMaritalStatus', () => {
  it('recognizes single variants', () => {
    expect(isSingleMaritalStatus('SOLTERO/A')).toBe(true);
    expect(isSingleMaritalStatus(' soltera ')).toBe(true);
    expect(isSingleMaritalStatus('SOLTERO')).toBe(true);
  });

  it('treats other states as non-single', () => {
    expect(isSingleMaritalStatus('CASADO/A')).toBe(false);
    expect(isSingleMaritalStatus('UNIÓN DE HECHO')).toBe(false);
    expect(isSingleMaritalStatus('')).toBe(false);
  });
});

describe('requiredDocCount', () => {
  const catalog = {
    Documents: [
      { Key: 'cedula_front', Required: true, ExemptIfSingle: false },
      { Key: 'marriage_certificate', Required: true, ExemptIfSingle: true },
    ],
  } as Catalog;

  it('exempts single employees from the marriage certificate', () => {
    expect(requiredDocCount(catalog, { MaritalStatus: 'SOLTERO/A' })).toBe(1);
  });

  it('requires the marriage certificate for non-single employees', () => {
    expect(requiredDocCount(catalog, { MaritalStatus: 'CASADO/A' })).toBe(2);
    expect(requiredDocCount(catalog, { MaritalStatus: '' })).toBe(2);
  });
});
