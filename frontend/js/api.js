// ============ API WRAPPER ============

const API_BASE = '';  // same origin via nginx

function getToken() {
  return localStorage.getItem('fv_token') || '';
}

function getCurrentUserId() {
  const token = getToken();
  if (!token) return '';
  try {
    const payload = JSON.parse(atob(token.split('.')[1]));
    return payload.user_id || '';
  } catch (e) {
    return '';
  }
}

async function api(path, options = {}) {
  const opts = {
    ...options,
    headers: {
      ...(options.headers || {}),
      'Authorization': 'Bearer ' + getToken()
    }
  };

  // Если body это объект — JSON.stringify и Content-Type
  if (opts.body && typeof opts.body === 'object' && !(opts.body instanceof FormData)) {
    opts.body = JSON.stringify(opts.body);
    opts.headers['Content-Type'] = 'application/json';
  }

  const res = await fetch(API_BASE + path, opts);

  if (res.status === 401) {
    logout();
    throw new Error('unauthorized');
  }

  let data = {};
  try { data = await res.json(); } catch(e) {}

  if (!res.ok) {
    const msg = data.error || res.statusText || 'request failed';
    throw new Error(msg);
  }

  return data;
}

function formatDate(s) {
  if (!s) return '—';
  const d = new Date(s);
  if (isNaN(d)) return s;
  return d.toLocaleString('ru-RU', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit'
  });
}

// Shortcuts
const apiGet    = (path) => api(path);
const apiPost   = (path, body) => api(path, { method: 'POST', body });
const apiPut    = (path, body) => api(path, { method: 'PUT', body });
const apiDelete = (path) => api(path, { method: 'DELETE' });