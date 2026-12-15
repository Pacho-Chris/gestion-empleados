(function () {
  const canvas = document.createElement('canvas');
  const MAX_SIDE = 1600;
  const JPEG_QUALITY = 0.85;
  const staged = new Map();

  function csrf() {
    const input = document.getElementById('docs-csrf');
    return input ? input.value : '';
  }

  function fitCanvas(width, height) {
    const scale = Math.min(1, MAX_SIDE / Math.max(width, height));
    canvas.width = Math.max(1, Math.round(width * scale));
    canvas.height = Math.max(1, Math.round(height * scale));
    return canvas.getContext('2d');
  }

  function loadImage(file) {
    return new Promise(function (resolve, reject) {
      const url = URL.createObjectURL(file);
      const img = new Image();
      img.onload = function () { URL.revokeObjectURL(url); resolve(img); };
      img.onerror = function () { URL.revokeObjectURL(url); reject(new Error('No se pudo leer la imagen')); };
      img.src = url;
    });
  }

  async function fileToJpeg(file) {
    if (typeof createImageBitmap === 'function') {
      const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' });
      const ctx = fitCanvas(bitmap.width, bitmap.height);
      ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      if (bitmap.close) bitmap.close();
    } else {
      const img = await loadImage(file);
      const ctx = fitCanvas(img.naturalWidth, img.naturalHeight);
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
    }
    return new Promise(function (resolve, reject) {
      canvas.toBlob(function (result) {
        if (result) resolve(result);
        else reject(new Error('No se pudo procesar la imagen'));
      }, 'image/jpeg', JPEG_QUALITY);
    });
  }

  function cardFor(category) {
    return document.querySelector('[data-doc-card="' + category + '"]');
  }

  function renderStaged(category) {
    const card = cardFor(category);
    if (!card) return;
    const box = card.querySelector('[data-selection]');
    if (!box) return;
    const entry = staged.get(category);
    const name = box.querySelector('[data-selection-name]');
    const thumb = box.querySelector('[data-selection-preview]');
    const confirm = box.querySelector('[data-upload-confirm]');
    const clear = box.querySelector('[data-selection-clear]');
    if (!entry) {
      box.hidden = true;
      if (thumb) {
        thumb.hidden = true;
        thumb.removeAttribute('src');
      }
      if (confirm) confirm.disabled = false;
      if (clear) clear.disabled = false;
      return;
    }
    box.hidden = false;
    if (name) name.textContent = entry.filename || 'Archivo seleccionado';
    if (thumb) {
      if (entry.previewURL) {
        thumb.src = entry.previewURL;
        thumb.hidden = false;
      } else {
        thumb.hidden = true;
        thumb.removeAttribute('src');
      }
    }
    if (confirm) confirm.disabled = false;
    if (clear) clear.disabled = false;
  }

  function setStaged(category, fileBlob, filename) {
    const existing = staged.get(category);
    if (existing && existing.previewURL) URL.revokeObjectURL(existing.previewURL);
    const isImage = fileBlob.type && fileBlob.type.indexOf('image/') === 0;
    staged.set(category, {
      blob: fileBlob,
      filename: filename || 'documento',
      previewURL: isImage ? URL.createObjectURL(fileBlob) : '',
    });
    renderStaged(category);
  }

  function clearStaged(category) {
    const existing = staged.get(category);
    if (existing && existing.previewURL) URL.revokeObjectURL(existing.previewURL);
    staged.delete(category);
    renderStaged(category);
  }

  async function upload(category, fileBlob, filename) {
    const form = new FormData();
    form.append('_csrf', csrf());
    form.append('image', fileBlob, filename || 'captura.jpg');
    try {
      const response = await fetch('/portal/docs/' + encodeURIComponent(category), {
        method: 'POST',
        body: form,
        headers: { 'HX-Request': 'true' },
      });
      const html = await response.text();
      if (!response.ok) throw new Error('No se pudo subir el documento');
      const parsed = new DOMParser().parseFromString(html, 'text/html');
      const fresh = parsed.querySelector('#docs-card');
      const current = document.getElementById('docs-card');
      if (fresh && current) {
        current.replaceWith(fresh);
        return true;
      }
      throw new Error('Respuesta no válida');
    } catch (err) {
      alert('No se pudo subir el documento. Inténtalo de nuevo.');
      return false;
    }
  }

  const depPreviews = new WeakMap();

  function syncDepForm(form) {
    if (!form) return;
    const typeSelect = form.querySelector('[data-dep-type]');
    if (!typeSelect) return;
    const type = typeSelect.value;
    form.querySelectorAll('[data-dep-group]').forEach(function (group) {
      const active = group.dataset.depGroup === type;
      group.hidden = !active;
      group.querySelectorAll('[data-dep-file]').forEach(function (input) {
        input.disabled = !active;
        if (!active) {
          input.value = '';
          const url = depPreviews.get(input);
          if (url) {
            URL.revokeObjectURL(url);
            depPreviews.delete(input);
          }
          const box = form.querySelector('[data-dep-selection="' + input.dataset.depFile + '"]');
          if (box) box.hidden = true;
        }
      });
    });
    const activeGroup = form.querySelector('[data-dep-group="' + type + '"]');
    const inputs = activeGroup ? Array.from(activeGroup.querySelectorAll('[data-dep-file]')) : [];
    const ready = inputs.length > 0 && inputs.every(function (input) {
      return input.files && input.files[0];
    });
    const submit = form.querySelector('[data-dep-submit]');
    if (submit) submit.hidden = !ready;
  }

  document.addEventListener('click', async function (event) {
    const confirm = event.target.closest('[data-upload-confirm]');
    if (confirm) {
      const category = confirm.dataset.uploadConfirm;
      const entry = staged.get(category);
      if (!entry) return;
      confirm.disabled = true;
      const ok = await upload(category, entry.blob, entry.filename);
      if (ok) {
        clearStaged(category);
      } else {
        confirm.disabled = false;
      }
      return;
    }
    const clear = event.target.closest('[data-selection-clear]');
    if (clear) {
      const category = clear.dataset.selectionClear;
      const card = cardFor(category);
      const input = card ? card.querySelector('[data-upload]') : null;
      if (input) input.value = '';
      clearStaged(category);
      return;
    }
    const depClear = event.target.closest('[data-dep-clear]');
    if (depClear) {
      const form = depClear.closest('form');
      if (!form) return;
      const key = depClear.dataset.depClear;
      const input = form.querySelector('[data-dep-file="' + key + '"]');
      if (input) {
        input.value = '';
        const url = depPreviews.get(input);
        if (url) {
          URL.revokeObjectURL(url);
          depPreviews.delete(input);
        }
      }
      const box = form.querySelector('[data-dep-selection="' + key + '"]');
      if (box) box.hidden = true;
      syncDepForm(form);
      return;
    }
  });

  document.addEventListener('change', async function (event) {
    const depType = event.target.closest('[data-dep-type]');
    if (depType) {
      syncDepForm(depType.closest('form'));
      return;
    }
    const depInput = event.target.closest('[data-dep-file]');
    if (depInput) {
      const form = depInput.closest('form');
      if (!form) return;
      const key = depInput.dataset.depFile;
      const box = form.querySelector('[data-dep-selection="' + key + '"]');
      const previous = depPreviews.get(depInput);
      if (previous) {
        URL.revokeObjectURL(previous);
        depPreviews.delete(depInput);
      }
      if (!box) return;
      const preview = box.querySelector('[data-dep-preview]');
      const name = box.querySelector('[data-dep-name]');
      const file = depInput.files && depInput.files[0];
      if (!file) {
        box.hidden = true;
        syncDepForm(form);
        return;
      }
      box.hidden = false;
      if (name) name.textContent = file.name || 'Archivo seleccionado';
      if (preview) {
        if (file.type && file.type.indexOf('image/') === 0) {
          const url = URL.createObjectURL(file);
          depPreviews.set(depInput, url);
          preview.src = url;
          preview.hidden = false;
        } else {
          preview.hidden = true;
          preview.removeAttribute('src');
        }
      }
      syncDepForm(form);
      return;
    }
    const input = event.target.closest('[data-upload]');
    if (!input || !input.files || !input.files[0]) return;
    const file = input.files[0];
    const category = input.dataset.upload;
    input.value = '';
    try {
      const isPdf = file.type === 'application/pdf' || /\.pdf$/i.test(file.name);
      if (isPdf) {
        setStaged(category, file, file.name || 'documento.pdf');
      } else {
        const jpeg = await fileToJpeg(file);
        const base = (file.name || 'imagen').replace(/\.[^.]+$/, '');
        setStaged(category, jpeg, base + '.jpg');
      }
    } catch (err) {
      alert('No se pudo procesar el archivo. Revisa que sea del tipo permitido.');
    }
  });
  document.querySelectorAll('form.dep-upload').forEach(syncDepForm);
})();
