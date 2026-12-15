(function () {
  const modal = document.getElementById('doc-modal');
  if (!modal) return;

  const video = document.getElementById('doc-video');
  const canvas = document.getElementById('doc-canvas');
  const preview = document.getElementById('doc-preview');
  const guide = document.getElementById('doc-guide');
  const title = document.getElementById('doc-modal-title');
  const cameraError = document.getElementById('doc-camera-error');
  const btnClose = document.getElementById('doc-close');
  const btnSwitch = document.getElementById('doc-switch');
  const btnCapture = document.getElementById('doc-capture');
  const btnRetry = document.getElementById('doc-retry');
  const btnSave = document.getElementById('doc-save');

  const MAX_SIDE = 1600;
  const JPEG_QUALITY = 0.85;
  const staged = new Map();

  let stream = null;
  let currentCategory = '';
  let currentCapture = 'document';
  let facing = 'environment';
  let blob = null;
  let previewURL = '';

  function csrf() {
    const input = document.getElementById('docs-csrf');
    return input ? input.value : '';
  }

  function stopStream() {
    if (stream) {
      stream.getTracks().forEach(function (track) { track.stop(); });
      stream = null;
    }
    video.srcObject = null;
  }

  function clearPreview() {
    if (previewURL) {
      URL.revokeObjectURL(previewURL);
      previewURL = '';
    }
    preview.hidden = true;
    preview.removeAttribute('src');
  }

  function resetStage() {
    clearPreview();
    blob = null;
    video.hidden = false;
    guide.hidden = false;
    btnCapture.hidden = false;
    btnRetry.hidden = true;
    btnSave.hidden = true;
    btnSwitch.hidden = false;
  }

  function showError(message) {
    cameraError.textContent = message;
    cameraError.hidden = false;
    video.hidden = true;
    guide.hidden = true;
    btnCapture.hidden = true;
    btnSwitch.hidden = true;
  }

  function hideError() {
    cameraError.hidden = true;
    cameraError.textContent = '';
  }

  async function startCamera() {
    stopStream();
    hideError();
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      showError('Este navegador no permite usar la cámara. Usa “Elegir archivo”.');
      return;
    }
    facing = currentCapture === 'face' ? 'user' : 'environment';
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: {
          facingMode: { ideal: facing },
          width: { ideal: 1600 },
          height: { ideal: 1200 },
        },
      });
      video.srcObject = stream;
      video.hidden = false;
      guide.hidden = false;
      btnCapture.hidden = false;
      btnSwitch.hidden = false;
      await video.play().catch(function () {});
    } catch (err) {
      showError('No se pudo abrir la cámara. Revisa el permiso o usa “Elegir archivo”.');
    }
  }

  function openModal(category, capture, label) {
    currentCategory = category;
    currentCapture = capture || 'document';
    title.textContent = label || 'Tomar foto';
    guide.className = 'guide ' + (currentCapture === 'face' ? 'guide-face' : 'guide-document');
    resetStage();
    modal.hidden = false;
    startCamera();
  }

  function closeModal() {
    modal.hidden = true;
    stopStream();
    clearPreview();
    blob = null;
  }

  function fitCanvas(width, height) {
    const scale = Math.min(1, MAX_SIDE / Math.max(width, height));
    canvas.width = Math.max(1, Math.round(width * scale));
    canvas.height = Math.max(1, Math.round(height * scale));
    return canvas.getContext('2d');
  }

  function captureFrame() {
    if (!video.videoWidth || !video.videoHeight) return;
    const ctx = fitCanvas(video.videoWidth, video.videoHeight);
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob(function (result) {
      if (!result) {
        showError('No se pudo capturar la foto. Inténtalo de nuevo.');
        return;
      }
      blob = result;
      clearPreview();
      previewURL = URL.createObjectURL(result);
      preview.src = previewURL;
      preview.hidden = false;
      video.hidden = true;
      guide.hidden = true;
      btnCapture.hidden = true;
      btnSwitch.hidden = true;
      btnRetry.hidden = false;
      btnSave.hidden = false;
      hideError();
    }, 'image/jpeg', JPEG_QUALITY);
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
      if (!modal.hidden) {
        showError('No se pudo subir el documento. Inténtalo de nuevo.');
        return false;
      }
      alert('No se pudo subir el documento. Inténtalo de nuevo.');
      return false;
    }
  }

  btnClose.addEventListener('click', closeModal);
  modal.addEventListener('click', function (event) {
    if (event.target === modal) closeModal();
  });

  btnCapture.addEventListener('click', captureFrame);
  btnRetry.addEventListener('click', function () {
    resetStage();
    startCamera();
  });
  btnSwitch.addEventListener('click', startCamera);
  btnSave.addEventListener('click', function () {
    if (!blob) return;
    setStaged(currentCategory, blob, 'captura.jpg');
    closeModal();
  });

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
      const input = form.querySelector('[data-dep-file]');
      if (input) input.value = '';
      if (form._depPreviewURL) {
        URL.revokeObjectURL(form._depPreviewURL);
        form._depPreviewURL = '';
      }
      const box = form.querySelector('[data-dep-selection]');
      if (box) box.hidden = true;
      return;
    }
    const button = event.target.closest('[data-doc]');
    if (button) openModal(button.dataset.doc, button.dataset.capture, button.dataset.label);
  });

  document.addEventListener('change', async function (event) {
    const depInput = event.target.closest('[data-dep-file]');
    if (depInput) {
      const form = depInput.closest('form');
      const box = form ? form.querySelector('[data-dep-selection]') : null;
      if (!form || !box) return;
      if (form._depPreviewURL) {
        URL.revokeObjectURL(form._depPreviewURL);
        form._depPreviewURL = '';
      }
      const preview = box.querySelector('[data-dep-preview]');
      const name = box.querySelector('[data-dep-name]');
      const file = depInput.files && depInput.files[0];
      if (!file) {
        box.hidden = true;
        return;
      }
      box.hidden = false;
      if (name) name.textContent = file.name || 'Archivo seleccionado';
      if (preview) {
        if (file.type && file.type.indexOf('image/') === 0) {
          const url = URL.createObjectURL(file);
          form._depPreviewURL = url;
          preview.src = url;
          preview.hidden = false;
        } else {
          preview.hidden = true;
          preview.removeAttribute('src');
        }
      }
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
})();
