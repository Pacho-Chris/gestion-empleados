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
      showError('Este navegador no permite usar la cámara. Usa “Elegir imagen”.');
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
      showError('No se pudo abrir la cámara. Revisa el permiso o usa “Elegir imagen”.');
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

  async function upload(category, imageBlob, filename) {
    const form = new FormData();
    form.append('_csrf', csrf());
    form.append('image', imageBlob, filename || 'captura.jpg');
    try {
      const response = await fetch('/portal/docs/' + encodeURIComponent(category), {
        method: 'POST',
        body: form,
        headers: { 'HX-Request': 'true' },
      });
      const html = await response.text();
      if (!response.ok) throw new Error('No se pudo subir la imagen');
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
        showError('No se pudo subir la imagen. Inténtalo de nuevo.');
        return false;
      }
      alert('No se pudo subir la imagen. Inténtalo de nuevo.');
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
  btnSave.addEventListener('click', async function () {
    if (!blob) return;
    btnSave.disabled = true;
    const ok = await upload(currentCategory, blob, 'captura.jpg');
    btnSave.disabled = false;
    if (ok) closeModal();
  });

  document.addEventListener('click', function (event) {
    const button = event.target.closest('[data-doc]');
    if (!button) return;
    openModal(button.dataset.doc, button.dataset.capture, button.dataset.label);
  });

  document.addEventListener('change', async function (event) {
    const input = event.target.closest('[data-upload]');
    if (!input || !input.files || !input.files[0]) return;
    const file = input.files[0];
    const category = input.dataset.upload;
    input.value = '';
    try {
      const isPdf = file.type === 'application/pdf' || /\.pdf$/i.test(file.name);
      if (isPdf) {
        await upload(category, file, file.name || 'documento.pdf');
      } else {
        const jpeg = await fileToJpeg(file);
        await upload(category, jpeg, 'imagen.jpg');
      }
    } catch (err) {
      alert('No se pudo procesar el archivo. Revisa que sea del tipo permitido.');
    }
  });
})();
