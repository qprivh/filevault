// ============ UI HELPERS ============
function showSection(name) {
  const sections = ['files', 'upload', 'shared', 'teams', 'conflicts', 'team-view'];
  sections.forEach(s => {
    const el = document.getElementById('section-' + s);
    if (el) el.style.display = 'none';
  });

  const target = document.getElementById('section-' + name);
  if (target) target.style.display = 'block';

  document.querySelectorAll('.sidebar-item').forEach(item => item.classList.remove('active'));
  const items = document.querySelectorAll('.sidebar-item');
  const sectionMap = { files: 0, upload: 1, shared: 2, teams: 3, conflicts: 4 };
  // team-view does NOT activate any sidebar item (it's a sub-view of Teams)
  if (sectionMap[name] !== undefined && items[sectionMap[name]]) {
    items[sectionMap[name]].classList.add('active');
  } else if (name === 'team-view' && items[3]) {
    items[3].classList.add('active'); // keep Teams highlighted
  }

  if (name === 'files')     loadFiles();
  if (name === 'shared')    loadShared();
  if (name === 'teams')     loadTeams();
  if (name === 'conflicts') loadConflicts();
}

function closeModal() {
  document.getElementById('history-modal').classList.remove('open');
}

function closeTeamModal() {
  document.getElementById('team-modal').classList.remove('open');
}

function closeConflictModal() {
  document.getElementById('conflict-modal').classList.remove('open');
}

function getFileIcon(name) {
  const ext = (name || '').split('.').pop().toLowerCase();
  const icons = { pdf: '📕', doc: '📝', docx: '📝', xls: '📊', xlsx: '📊',
                  jpg: '🖼️', jpeg: '🖼️', png: '🖼️', gif: '🎞️', mp4: '🎬',
                  zip: '📦', js: '⚡', go: '🐹', py: '🐍', txt: '📄', md: '📋' };
  return icons[ext] || '📄';
}

function formatSize(bytes) {
  if (!bytes) return '0 B';
  if (bytes < 1024) return bytes + ' B';
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
  return (bytes / 1024 / 1024).toFixed(1) + ' MB';
}

let toastTimer;
function showToast(msg, type = 'success') {
  const t = document.getElementById('toast');
  t.textContent = msg;
  t.className = 'toast ' + type + ' show';
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('show'), 3000);
}

// Confirm modal — заменяет системный confirm()
function showConfirmModal(title, body, onConfirm) {
  document.getElementById('confirm-title').textContent = title;
  document.getElementById('confirm-body').textContent = body;
  document.getElementById('confirm-modal').classList.add('open');

  const okBtn = document.getElementById('confirm-ok');
  const cancelBtn = document.getElementById('confirm-cancel');

  const cleanup = () => {
    document.getElementById('confirm-modal').classList.remove('open');
    okBtn.onclick = null;
    cancelBtn.onclick = null;
  };

  cancelBtn.onclick = cleanup;
  okBtn.onclick = () => {
    cleanup();
    onConfirm();
  };
}