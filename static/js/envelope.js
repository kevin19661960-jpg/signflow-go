if (!requireAuth()) {}

document.getElementById('user-name').textContent = localStorage.getItem('userName') || '';

const envelopeId = window.location.pathname.split('/').pop();

function escHtml(str) {
  return String(str).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
}

async function load() {
  const data = await API.get(`/api/envelopes/${envelopeId}`);
  if (data.error) { showError('alert-msg', data.error); return; }

  const { envelope: env, recipients, fields } = data;
  const auditData = await API.get(`/api/envelopes/${envelopeId}/audit`);

  const actions = [];
  if (env.status === 'completed') {
    actions.push(`<a href="/api/envelopes/${envelopeId}/download" class="btn btn-success">⬇ Download Signed PDF</a>`);
  }
  if (env.status === 'sent' || env.status === 'draft') {
    actions.push(`<button class="btn btn-danger" onclick="voidEnvelope()">Void Envelope</button>`);
  }

  const baseUrl = window.location.origin;

  const recipientsHtml = recipients.map(r => `
    <div class="recipient-row">
      <div>
        <div style="display:flex;align-items:center;gap:8px">
          <h4>${escHtml(r.name)}</h4>
          ${statusBadge(r.status)}
        </div>
        <p class="text-muted text-sm mt-1">${escHtml(r.email)} · Sign order: ${r.sign_order}</p>
        ${r.signed_at ? `<p class="text-sm mt-1" style="color:var(--success)">Signed at ${formatDate(r.signed_at)}</p>` : ''}
      </div>
      <div style="display:flex;gap:6px;flex-wrap:wrap">
        <button class="btn btn-secondary btn-sm" onclick="copyLink('${baseUrl}/sign/${r.token}')">Copy Sign Link</button>
      </div>
    </div>`).join('');

  const auditHtml = (Array.isArray(auditData) ? auditData : []).map(e => {
    const icons = { created:'C', sent:'S', signed:'✓', completed:'★', voided:'V', declined:'D' };
    return `
    <div class="audit-item">
      <div class="audit-dot">${icons[e.action] || '•'}</div>
      <div class="audit-content">
        <div class="audit-title">${escHtml(e.actor_name)} <span style="font-weight:400;color:var(--gray-500)">${e.action}</span></div>
        <div class="audit-meta">${formatDate(e.created_at)} ${e.ip_address ? '· ' + e.ip_address : ''}</div>
      </div>
    </div>`;
  }).join('');

  document.getElementById('content').innerHTML = `
    <div style="display:flex;align-items:flex-start;justify-content:space-between;flex-wrap:wrap;gap:16px;margin-bottom:24px">
      <div>
        <h1 style="font-size:1.5rem;font-weight:700">${escHtml(env.title)}</h1>
        <div style="display:flex;align-items:center;gap:10px;margin-top:8px">
          ${statusBadge(env.status)}
          <span class="text-muted text-sm">Created ${formatDate(env.created_at)}</span>
          ${env.completed_at ? `<span class="text-sm" style="color:var(--success)">Completed ${formatDate(env.completed_at)}</span>` : ''}
        </div>
        ${env.message ? `<p style="margin-top:8px;color:var(--gray-600)">${escHtml(env.message)}</p>` : ''}
      </div>
      <div style="display:flex;gap:8px;flex-wrap:wrap">${actions.join('')}</div>
    </div>

    <div style="display:grid;grid-template-columns:1fr 1fr;gap:24px">
      <div>
        <div class="card mb-4">
          <div class="card-header"><h2>Recipients</h2></div>
          <div class="card-body">
            ${recipients.length ? recipientsHtml : '<p class="text-muted">No recipients</p>'}
          </div>
        </div>
        <div class="card">
          <div class="card-header"><h2>Document</h2></div>
          <div class="card-body">
            <p class="text-sm"><strong>File:</strong> ${escHtml(env.file_name)}</p>
            <p class="text-sm mt-2"><strong>Pages:</strong> ${env.page_count}</p>
            <a href="/api/envelopes/${envelopeId}/document" target="_blank" class="btn btn-secondary btn-sm mt-3">View Document</a>
          </div>
        </div>
      </div>
      <div>
        <div class="card">
          <div class="card-header"><h2>Audit Trail</h2></div>
          <div class="card-body">
            <div class="audit-trail">
              ${auditHtml || '<p class="text-muted">No events yet</p>'}
            </div>
          </div>
        </div>
      </div>
    </div>
  `;
}

async function voidEnvelope() {
  if (!confirm('Void this envelope? This cannot be undone.')) return;
  const res = await API.post(`/api/envelopes/${envelopeId}/void`, {});
  if (res.error) { alert(res.error); return; }
  load();
}

function copyLink(url) {
  navigator.clipboard.writeText(url).then(() => {
    alert('Sign link copied to clipboard:\n' + url);
  });
}

load();
