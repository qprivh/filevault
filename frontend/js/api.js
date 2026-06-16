// ============ API WRAPPER ============

const API_BASE = '/api/v1';  // versioned same-origin API via nginx

function getToken() {
  return localStorage.getItem('fv_token') || '';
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

  const normalizedPath = path.startsWith(API_BASE + '/')
    ? path.slice(API_BASE.length)
    : (path.startsWith('/api/') ? path.replace(/^\/api/, '') : path);
  const res = await fetch(API_BASE + normalizedPath, opts);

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

// Shortcuts
const apiGet    = (path) => api(path);
const apiPost   = (path, body) => api(path, { method: 'POST', body });
const apiPut    = (path, body) => api(path, { method: 'PUT', body });
const apiDelete = (path) => api(path, { method: 'DELETE' });