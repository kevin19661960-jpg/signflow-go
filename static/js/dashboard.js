if (!requireAuth()) {}

document.getElementById('user-name').textContent = localStorage.getItem('userName') || '';

function logout() {
  localStorage.clear();
  window.location.href = '/';
}

async function loadEnvelopes() {
  const data = await API.get('/api/envelopes');
  if (data.error) {
    showError('alert-msg', data.error);
    return;
  }
  const tbody = document.getElementById('envelopes-tbody');
  if (!data || data.length === 0) {
    tbody.innerHTML = '<tr><td colspan="5" style="text-align:center;padding:40px;color:var(--gray-400)">No envelopes yet. <a href="/envelope/new">Create one</a>.</td></tr>';
    return;
  }
  tbody.innerHTML = data.map(env => {
    const actions = [];
    actions.push(`<a href="/envelope/${env.id}" class="btn btn-secondary btn-sm">View</a>`);
    if (env.status === 'sent' || env.status === 'draft') {
      actions.push(`<button class="btn btn-danger btn-sm" onclick="voidEnvelope('${env.id}')">Void</button>`);
    }
    if (env.status === 'completed') {
      actions.push(`<a href="/api/envelopes/${env.id}/download" class="btn btn-success btn-sm">Download</a>`);
    }
    return `<tr>
      <td><a href="/envelope/${env.id}" style="font-weight:500">${escHtml(env.title)}</a></td>
      <td><span class="text-muted">—</span></td>
      <td>${statusBadge(env.status)}</td>
      <td class="text-muted">${formatDate(env.created_at)}</td>
      <td><div style="display:flex;gap:6px">${actions.join('')}</div></td>
    </tr>`;
  }).join('');
}

async function voidEnvelope(id) {
  if (!confirm('Void this envelope? This cannot be undone.')) return;
  const res = await API.post(`/api/envelopes/${id}/void`, {});
  if (res.error) { alert(res.error); return; }
  loadEnvelopes();
}

function escHtml(str) {
  return str.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
}

loadEnvelopes();
