if (!requireAuth()) {}

let currentStep = 1;
let envelopeId = null;
let recipients = []; // {id, name, email, sign_order, color}
let fields = [];     // {id, recipient_id, type, page, x, y, width, height, color}
let selectedRecipientIdx = 0;
let selectedFieldType = 'signature';
let pdfDoc = null;
let pageCanvases = []; // [{canvas, pageNum, scale}]

const COLORS = ['#1a56db','#0e9f6e','#d97706','#e02424','#7c3aed','#db2777'];

function gotoStep(n) {
  document.getElementById(`step-${currentStep}`).classList.remove('active');
  document.getElementById(`step-ind-${currentStep}`).classList.remove('active');
  currentStep = n;
  document.getElementById(`step-${n}`).classList.add('active');
  document.getElementById(`step-ind-${n}`).classList.add('active');
  for (let i = 1; i < n; i++) {
    document.getElementById(`step-ind-${i}`).classList.add('done');
    document.getElementById(`conn-${i}`).classList.add('done');
  }
}

async function uploadStep() {
  hideAlert('alert-msg');
  const title = document.getElementById('env-title').value.trim();
  const message = document.getElementById('env-message').value.trim();
  const fileInput = document.getElementById('env-file');
  if (!title) { showError('alert-msg', 'Title is required'); return; }
  if (!fileInput.files[0]) { showError('alert-msg', 'Please select a PDF file'); return; }

  const file = fileInput.files[0];
  // count pages using PDF.js
  const arrayBuffer = await file.arrayBuffer();
  let pageCount = 1;
  try {
    const tmpDoc = await pdfjsLib.getDocument({ data: arrayBuffer.slice(0) }).promise;
    pageCount = tmpDoc.numPages;
    pdfDoc = tmpDoc;
  } catch(e) { console.warn('pdf count failed', e); }

  const form = new FormData();
  form.append('file', file);
  form.append('title', title);
  form.append('message', message);
  form.append('page_count', pageCount);

  const res = await API.upload('/api/envelopes', form);
  if (res.error) { showError('alert-msg', res.error); return; }
  envelopeId = res.id;
  gotoStep(2);
}

async function addRecipient() {
  hideAlert('alert-msg');
  const name = document.getElementById('rec-name').value.trim();
  const email = document.getElementById('rec-email').value.trim();
  const sign_order = parseInt(document.getElementById('rec-order').value) || 1;
  if (!name || !email) { showError('alert-msg', 'Name and email required'); return; }

  const res = await API.post(`/api/envelopes/${envelopeId}/recipients`, { name, email, sign_order });
  if (res.error) { showError('alert-msg', res.error); return; }

  const color = COLORS[recipients.length % COLORS.length];
  recipients.push({ ...res, color });
  document.getElementById('rec-name').value = '';
  document.getElementById('rec-email').value = '';
  document.getElementById('rec-order').value = sign_order + 1;
  renderRecipientList();
}

function renderRecipientList() {
  const container = document.getElementById('recipients-list');
  if (recipients.length === 0) {
    container.innerHTML = '<p class="text-muted text-sm">No recipients added yet.</p>';
    return;
  }
  container.innerHTML = recipients.map((r, i) => `
    <div class="recipient-row">
      <div style="display:flex;align-items:center;gap:10px">
        <div style="width:12px;height:12px;border-radius:50%;background:${r.color}"></div>
        <div class="recipient-info">
          <h4>${escHtml(r.name)}</h4>
          <p>${escHtml(r.email)} · Order ${r.sign_order}</p>
        </div>
      </div>
      <button class="btn btn-danger btn-sm" onclick="removeRecipient(${i})">Remove</button>
    </div>`).join('');
}

async function removeRecipient(idx) {
  const r = recipients[idx];
  await API.delete(`/api/envelopes/${envelopeId}/recipients/${r.id}`);
  recipients.splice(idx, 1);
  fields = fields.filter(f => f.recipient_id !== r.id);
  renderRecipientList();
}

function recipientsStep() {
  hideAlert('alert-msg');
  if (recipients.length === 0) { showError('alert-msg', 'Add at least one recipient'); return; }
  gotoStep(3);
  renderRecipientChips();
  renderPDF();
}

function renderRecipientChips() {
  const container = document.getElementById('recipient-chips');
  container.innerHTML = recipients.map((r, i) => `
    <div class="recipient-chip ${i === selectedRecipientIdx ? 'selected' : ''}"
         style="color:${r.color};background:${r.color}18;"
         onclick="selectRecipient(${i})">
      ${escHtml(r.name)}
    </div>`).join('');
}

function selectRecipient(idx) {
  selectedRecipientIdx = idx;
  renderRecipientChips();
}

function selectFieldType(type) {
  selectedFieldType = type;
  document.querySelectorAll('.field-type-btn').forEach(b => b.classList.remove('active'));
  document.getElementById(`ft-${type}`).classList.add('active');
}

async function renderPDF() {
  const container = document.getElementById('pdf-pages-container');
  container.innerHTML = '';
  pageCanvases = [];

  if (!pdfDoc) {
    // load from server
    const url = `/api/envelopes/${envelopeId}/document`;
    pdfDoc = await pdfjsLib.getDocument({ url, httpHeaders: { 'Authorization': 'Bearer ' + API.token() } }).promise;
  }

  const viewport_el = document.getElementById('pdf-viewport');
  const scale = Math.min(1.5, (viewport_el.clientWidth - 64) / 612);

  for (let pageNum = 1; pageNum <= pdfDoc.numPages; pageNum++) {
    const page = await pdfDoc.getPage(pageNum);
    const viewport = page.getViewport({ scale });
    const canvas = document.createElement('canvas');
    canvas.width = viewport.width;
    canvas.height = viewport.height;
    canvas.className = 'pdf-canvas';
    const ctx = canvas.getContext('2d');
    await page.render({ canvasContext: ctx, viewport }).promise;

    const wrap = document.createElement('div');
    wrap.className = 'pdf-page-wrap';
    wrap.dataset.page = pageNum;
    wrap.style.width = viewport.width + 'px';
    wrap.style.height = viewport.height + 'px';
    wrap.appendChild(canvas);

    // click handler for placing fields
    wrap.addEventListener('click', (e) => {
      if (e.target.closest('.field-overlay')) return;
      const rect = wrap.getBoundingClientRect();
      const xPct = ((e.clientX - rect.left) / rect.width) * 100;
      const yPct = ((e.clientY - rect.top) / rect.height) * 100;
      placeField(pageNum, xPct, yPct, wrap, viewport.width, viewport.height);
    });

    container.appendChild(wrap);
    pageCanvases.push({ canvas, pageNum, scale, wrap, width: viewport.width, height: viewport.height });
  }

  // render existing fields
  renderAllFieldOverlays();
}

const FIELD_DIMS = {
  signature: { w: 20, h: 6 },
  initials: { w: 10, h: 6 },
  date: { w: 15, h: 5 },
  text: { w: 20, h: 5 },
};

async function placeField(page, xPct, yPct, wrap, pageW, pageH) {
  const rec = recipients[selectedRecipientIdx];
  const dims = FIELD_DIMS[selectedFieldType] || { w: 15, h: 5 };
  const x = Math.min(xPct, 100 - dims.w);
  const y = Math.min(yPct, 100 - dims.h);

  const res = await API.post(`/api/envelopes/${envelopeId}/fields`, {
    recipient_id: rec.id,
    type: selectedFieldType,
    page,
    x, y,
    width: dims.w,
    height: dims.h,
    required: 1,
  });
  if (res.error) { showError('alert-msg', res.error); return; }

  fields.push({ ...res, color: rec.color });
  renderAllFieldOverlays();
  updateFieldList();
}

function renderAllFieldOverlays() {
  // clear existing overlays
  document.querySelectorAll('.field-overlay').forEach(el => el.remove());

  for (const f of fields) {
    const pc = pageCanvases.find(p => p.pageNum === f.page);
    if (!pc) continue;
    const rec = recipients.find(r => r.id === f.recipient_id);
    const color = rec ? rec.color : '#1a56db';

    const el = document.createElement('div');
    el.className = 'field-overlay';
    el.style.cssText = `
      left:${f.x}%;top:${f.y}%;
      width:${f.width}%;height:${f.height}%;
      border-color:${color};
      color:${color};
      background:${color}18;
    `;
    el.innerHTML = `
      <span>${f.type}</span>
      <div class="remove-field" onclick="removeField('${f.id}')">×</div>
    `;
    pc.wrap.appendChild(el);
  }
}

async function removeField(fid) {
  await API.delete(`/api/envelopes/${envelopeId}/fields/${fid}`);
  fields = fields.filter(f => f.id !== fid);
  renderAllFieldOverlays();
  updateFieldList();
}

function updateFieldList() {
  const container = document.getElementById('placed-fields-list');
  if (fields.length === 0) { container.textContent = 'None yet'; return; }
  container.innerHTML = fields.map(f => {
    const rec = recipients.find(r => r.id === f.recipient_id);
    return `<div style="margin-bottom:4px">
      <span style="color:${rec ? rec.color : '#000'};font-weight:600">${f.type}</span>
      <span style="color:var(--gray-400)"> p.${f.page} · ${rec ? rec.name.split(' ')[0] : ''}</span>
    </div>`;
  }).join('');
}

async function sendEnvelope() {
  hideAlert('alert-msg');
  const res = await API.post(`/api/envelopes/${envelopeId}/send`, {});
  if (res.error) { showError('alert-msg', res.error); return; }
  window.location.href = `/envelope/${envelopeId}`;
}

function escHtml(str) {
  return String(str).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
}

// init
renderRecipientList();
selectFieldType('signature');
