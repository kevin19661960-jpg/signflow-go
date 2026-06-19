const API = {
  base: '',
  token: () => localStorage.getItem('token'),
  headers: () => ({
    'Content-Type': 'application/json',
    'Authorization': 'Bearer ' + API.token()
  }),
  get: (url) => fetch(url, { headers: API.headers() }).then(r => r.json()),
  post: (url, body) => fetch(url, {
    method: 'POST',
    headers: API.headers(),
    body: JSON.stringify(body)
  }).then(r => r.json()),
  delete: (url) => fetch(url, { method: 'DELETE', headers: API.headers() }).then(r => r.json()),
  upload: (url, form) => fetch(url, {
    method: 'POST',
    headers: { 'Authorization': 'Bearer ' + API.token() },
    body: form
  }).then(r => r.json()),
};

function requireAuth() {
  if (!API.token()) {
    window.location.href = '/';
    return false;
  }
  return true;
}

function statusBadge(status) {
  const map = {
    draft: 'badge-draft',
    sent: 'badge-sent',
    completed: 'badge-completed',
    voided: 'badge-voided',
    declined: 'badge-declined',
    pending: 'badge-pending',
    signed: 'badge-signed',
  };
  return `<span class="badge ${map[status] || 'badge-draft'}">${status}</span>`;
}

function showError(id, msg) {
  const el = document.getElementById(id);
  if (el) {
    el.className = 'alert alert-error';
    el.textContent = msg;
    el.classList.remove('hidden');
  }
}

function showSuccess(id, msg) {
  const el = document.getElementById(id);
  if (el) {
    el.className = 'alert alert-success';
    el.textContent = msg;
    el.classList.remove('hidden');
  }
}

function hideAlert(id) {
  const el = document.getElementById(id);
  if (el) el.classList.add('hidden');
}

function formatDate(str) {
  if (!str) return '-';
  return new Date(str).toLocaleString();
}
