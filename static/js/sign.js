const signToken = window.location.pathname.split('/').pop();
let signData = null;
let fieldValues = {}; // fieldId -> value
let activeFieldId = null;
let pdfDoc = null;
let pageCanvases = [];

// Signature canvas state
let sigCanvas = null, sigCtx = null, drawing = false;

function showStatusScreen(title, msg) {
  document.getElementById('main-content').classList.add('hidden');
  document.getElementById('status-screen').classList.remove('hidden');
  document.getElementById('status-title').textContent = title;
  document.getElementById('status-msg').textContent = msg;
}

async function init() {
  const res = await fetch(`/api/sign/${signToken}`).then(r => r.json());
  if (res.error) {
    showStatusScreen('Cannot Sign', res.error);
    return;
  }
  signData = res;
  const { envelope, recipient, fields } = res;

  // Render sidebar
  document.getElementById('sidebar-info').innerHTML = `
    <div>
      <p class="section-title">Document</p>
      <h3 style="font-size:1rem;font-weight:600">${escHtml(envelope.title)}</h3>
      ${envelope.message ? `<p class="text-sm text-muted mt-1">${escHtml(envelope.message)}</p>` : ''}
    </div>
    <div>
      <p class="section-title">Signing As</p>
      <p style="font-weight:600">${escHtml(recipient.name)}</p>
      <p class="text-sm text-muted">${escHtml(recipient.email)}</p>
    </div>
    <div>
      <p class="section-title">Fields to Complete</p>
      <div id="field-checklist"></div>
    </div>
  `;
  document.getElementById('sidebar-actions').classList.remove('hidden');

  // Load PDF
  const url = `/api/sign/${signToken}/document`;
  pdfDoc = await pdfjsLib.getDocument(url).promise;

  const viewer = document.getElementById('sign-viewer');
  const scale = Math.min(1.5, (viewer.clientWidth - 48) / 612);

  const container = document.getElementById('pdf-pages-container');
  for (let pageNum = 1; pageNum <= pdfDoc.numPages; pageNum++) {
    const page = await pdfDoc.getPage(pageNum);
    const viewport = page.getViewport({ scale });
    const canvas = document.createElement('canvas');
    canvas.width = viewport.width;
    canvas.height = viewport.height;
    canvas.className = 'pdf-canvas';
    await page.render({ canvasContext: canvas.getContext('2d'), viewport }).promise;

    const wrap = document.createElement('div');
    wrap.className = 'pdf-page-wrap';
    wrap.style.width = viewport.width + 'px';
    wrap.style.height = viewport.height + 'px';
    wrap.appendChild(canvas);
    container.appendChild(wrap);

    pageCanvases.push({ pageNum, wrap, width: viewport.width, height: viewport.height });
  }

  // Pre-fill date fields
  const today = new Date().toLocaleDateString();
  for (const f of fields) {
    if (f.type === 'date') fieldValues[f.id] = today;
  }

  renderFieldOverlays(fields);
  updateChecklist(fields);

  // init sig canvas
  sigCanvas = document.getElementById('sig-canvas');
  sigCtx = sigCanvas.getContext('2d');
  setupSigCanvas();
}

function renderFieldOverlays(fields) {
  document.querySelectorAll('.sign-field-overlay').forEach(e => e.remove());
  for (const f of fields) {
    const pc = pageCanvases.find(p => p.pageNum === f.page);
    if (!pc) continue;

    const el = document.createElement('div');
    el.className = 'sign-field-overlay';
    el.id = `field-${f.id}`;
    el.style.cssText = `left:${f.x}%;top:${f.y}%;width:${f.width}%;height:${f.height}%;`;

    const val = fieldValues[f.id];
    if (val) {
      el.classList.add('filled');
      if (f.type === 'signature' || f.type === 'initials') {
        const img = document.createElement('img');
        img.src = val;
        el.appendChild(img);
      } else {
        el.textContent = val;
      }
    } else {
      el.classList.add('empty');
      const label = { signature: '✍ Click to Sign', initials: '✒ Initials', date: '📅 Date', text: 'T Click to fill' };
      el.textContent = label[f.type] || f.type;
    }

    el.addEventListener('click', () => handleFieldClick(f));
    pc.wrap.appendChild(el);
  }
}

function handleFieldClick(f) {
  if (f.type === 'signature' || f.type === 'initials') {
    activeFieldId = f.id;
    document.getElementById('sig-modal-title').textContent = f.type === 'signature' ? 'Draw Signature' : 'Draw Initials';
    clearCanvas();
    document.getElementById('sig-modal').classList.remove('hidden');
  } else if (f.type === 'date') {
    fieldValues[f.id] = new Date().toLocaleDateString();
    renderFieldOverlays(signData.fields);
    updateChecklist(signData.fields);
  } else if (f.type === 'text') {
    const val = prompt('Enter text:', fieldValues[f.id] || '');
    if (val !== null) {
      fieldValues[f.id] = val;
      renderFieldOverlays(signData.fields);
      updateChecklist(signData.fields);
    }
  }
}

function updateChecklist(fields) {
  const el = document.getElementById('field-checklist');
  if (!el) return;
  el.innerHTML = fields.map(f => {
    const done = !!fieldValues[f.id];
    return `<div style="display:flex;align-items:center;gap:6px;margin-bottom:4px;font-size:0.85rem">
      <span style="color:${done ? 'var(--success)' : 'var(--gray-400)'}">
        ${done ? '✓' : '○'}
      </span>
      <span style="color:${done ? 'var(--gray-700)' : 'var(--gray-500)'}">${f.type} (page ${f.page})</span>
    </div>`;
  }).join('');
}

// Signature canvas
function setupSigCanvas() {
  const el = sigCanvas;
  let lastX = 0, lastY = 0;

  function getPos(e) {
    const rect = el.getBoundingClientRect();
    const src = e.touches ? e.touches[0] : e;
    return {
      x: (src.clientX - rect.left) * (el.width / rect.width),
      y: (src.clientY - rect.top) * (el.height / rect.height),
    };
  }

  el.addEventListener('mousedown', e => { drawing = true; const p = getPos(e); lastX = p.x; lastY = p.y; });
  el.addEventListener('mousemove', e => {
    if (!drawing) return;
    const p = getPos(e);
    sigCtx.beginPath();
    sigCtx.moveTo(lastX, lastY);
    sigCtx.lineTo(p.x, p.y);
    sigCtx.strokeStyle = '#1a1a1a';
    sigCtx.lineWidth = 2.5;
    sigCtx.lineCap = 'round';
    sigCtx.stroke();
    lastX = p.x; lastY = p.y;
  });
  el.addEventListener('mouseup', () => { drawing = false; });
  el.addEventListener('mouseleave', () => { drawing = false; });

  el.addEventListener('touchstart', e => { e.preventDefault(); drawing = true; const p = getPos(e); lastX = p.x; lastY = p.y; }, { passive: false });
  el.addEventListener('touchmove', e => {
    e.preventDefault();
    if (!drawing) return;
    const p = getPos(e);
    sigCtx.beginPath();
    sigCtx.moveTo(lastX, lastY);
    sigCtx.lineTo(p.x, p.y);
    sigCtx.strokeStyle = '#1a1a1a';
    sigCtx.lineWidth = 2.5;
    sigCtx.lineCap = 'round';
    sigCtx.stroke();
    lastX = p.x; lastY = p.y;
  }, { passive: false });
  el.addEventListener('touchend', () => { drawing = false; });
}

function clearCanvas() {
  sigCtx.clearRect(0, 0, sigCanvas.width, sigCanvas.height);
}

function closeModal() {
  document.getElementById('sig-modal').classList.add('hidden');
  activeFieldId = null;
}

function acceptSignature() {
  if (!activeFieldId) return;
  // check if anything drawn
  const imageData = sigCtx.getImageData(0, 0, sigCanvas.width, sigCanvas.height);
  const hasDrawing = imageData.data.some((v, i) => i % 4 === 3 && v > 0);
  if (!hasDrawing) { alert('Please draw your signature first'); return; }

  fieldValues[activeFieldId] = sigCanvas.toDataURL('image/png');
  closeModal();
  renderFieldOverlays(signData.fields);
  updateChecklist(signData.fields);
}

async function submitSignature() {
  // validate required fields
  const missing = signData.fields.filter(f => f.required && !fieldValues[f.id]);
  if (missing.length > 0) {
    alert(`Please complete all required fields: ${missing.map(f => f.type + ' on page ' + f.page).join(', ')}`);
    return;
  }

  const fieldsPayload = signData.fields.map(f => ({ id: f.id, value: fieldValues[f.id] || '' }));
  const res = await fetch(`/api/sign/${signToken}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ fields: fieldsPayload }),
  }).then(r => r.json());

  if (res.error) { alert(res.error); return; }

  // show thank you
  document.getElementById('main-content').classList.add('hidden');
  document.getElementById('thank-you-screen').classList.remove('hidden');
  document.getElementById('thank-you-screen').style.display = 'flex';
}

async function declineDocument() {
  if (!confirm('Are you sure you want to decline to sign this document?')) return;
  const res = await fetch(`/api/sign/${signToken}/decline`, { method: 'POST' }).then(r => r.json());
  if (res.error) { alert(res.error); return; }
  showStatusScreen('Declined', 'You have declined to sign this document.');
}

function escHtml(str) {
  return String(str).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
}

init();
