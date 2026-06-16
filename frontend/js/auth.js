// ============ AUTH ============

let userEmail = localStorage.getItem('fv_email') || '';

function switchTab(tab) {
  document.getElementById('login-form').style.display = tab === 'login' ? 'block' : 'none';
  document.getElementById('register-form').style.display = tab === 'register' ? 'block' : 'none';
  document.querySelectorAll('.tab-btn').forEach((b, i) => {
    b.classList.toggle('active', (tab === 'login' && i === 0) || (tab === 'register' && i === 1));
  });
}

async function login() {
  const email = document.getElementById('login-email').value;
  const password = document.getElementById('login-password').value;
  const err = document.getElementById('login-error');
  err.style.display = 'none';
  try {
    const res = await fetch(API_BASE + '/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password })
    });
    const data = await res.json();
    if (!res.ok) { err.textContent = data.error || 'Login failed'; err.style.display = 'block'; return; }
    localStorage.setItem('fv_token', data.access_token);
    localStorage.setItem('fv_email', email);
    userEmail = email;
    showApp();
  } catch(e) { err.textContent = 'Connection error'; err.style.display = 'block'; }
}

async function register() {
  const username = document.getElementById('reg-username').value;
  const email = document.getElementById('reg-email').value;
  const password = document.getElementById('reg-password').value;
  const err = document.getElementById('reg-error');
  err.style.display = 'none';
  try {
    const res = await fetch(API_BASE + '/auth/register', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, email, password })
    });
    const data = await res.json();
    if (!res.ok) { err.textContent = data.error || 'Registration failed'; err.style.display = 'block'; return; }
    showToast('Account created! Please login.', 'success');
    switchTab('login');
  } catch(e) { err.textContent = 'Connection error'; err.style.display = 'block'; }
}

function logout() {
  localStorage.removeItem('fv_token');
  localStorage.removeItem('fv_email');
  userEmail = '';
  document.getElementById('auth-page').style.display = 'flex';
  document.getElementById('app-page').style.display = 'none';
}

function showApp() {
  document.getElementById('auth-page').style.display = 'none';
  document.getElementById('app-page').style.display = 'flex';
  document.getElementById('user-email-display').textContent = userEmail;
  loadFiles();
}