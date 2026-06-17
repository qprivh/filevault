// ============ FILES ============

let currentFileId = '';
let selectedFiles = [];

// Reload whichever file grid is currently visible
function reloadCurrentFilesView() {
  const teamView = document.getElementById('section-team-view');
  if (teamView && teamView.style.display !== 'none' &&
      typeof currentTeamId !== 'undefined' && currentTeamId) {
    if (typeof loadTeamFiles === 'function') loadTeamFiles(currentTeamId);
    return;
  }
  const sharedView = document.getElementById('section-shared');
  if (sharedView && sharedView.style.display !== 'none') {
    if (typeof loadShared === 'function') loadShared();
    return;
  }
  loadFiles();
}

// Stop click bubbling from action buttons up to the card
document.addEventListener('click', (e) => {
  if (e.target.closest('.file-actions')) {
    e.stopPropagation();
  }
}, false);


async function loadFiles() {
  const grid = document.getElementById('files-grid');
  const empty = document.getElementById('empty-state');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px">Loading...</div>';
  try {
    const res = await fetch('/api/files/', {
      headers: { 'Authorization': 'Bearer ' + getToken() }
    });
    if (res.status === 401) { logout(); return; }
    const data = await res.json();
    const files = data.files || [];
    document.getElementById('files-count').textContent = files.length ? `(${files.length})` : '';
    if (files.length === 0) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }
    empty.style.display = 'none';
    grid.innerHTML = files.map(f => `
     <div class="file-card" onclick="openFileDetails('${f.file_id}','${f.filename}')" style="cursor:pointer;">
        <div class="file-icon">${getFileIcon(f.filename)}</div>
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <div class="file-name">${f.filename}</div>
          <span class="file-version">v${f.version}</span>
        </div>
        <div class="file-meta">
          <span>${formatSize(f.size)}</span>
        </div>
        <div class="file-actions">
            <button class="btn-icon" data-tooltip="History" onclick="showHistory('${f.file_id}','${f.filename}')">🕒</button>
            <button class="btn-icon" data-tooltip="Download" onclick="downloadFile('${f.file_id}','${f.filename}')">⬇️</button>
            <button class="btn-icon" data-tooltip="Share" onclick="openShareModal('${f.file_id}','${f.filename}')">🔗</button>
            <button class="btn-icon danger" data-tooltip="Delete" onclick="deleteFile('${f.file_id}')">🗑️</button>
        </div>
      </div>
    `).join('');
  } catch(e) {
    grid.innerHTML = '<div style="color:var(--danger);font-family:var(--mono);font-size:13px;padding:20px">Failed to load files</div>';
  }
}

// ── UPLOAD ──
function handleFileSelect(input) {
  selectedFiles = Array.from(input.files);
  input.value = '';
  renderSelectedFiles();
}

function renderSelectedFiles() {
  const list = document.getElementById('selected-files-list');
  const actions = document.getElementById('upload-actions');
  const btn = document.getElementById('upload-submit-btn');
  if (selectedFiles.length === 0) {
    list.style.display = 'none';
    actions.style.display = 'none';
    return;
  }
  list.style.display = 'block';
  actions.style.display = 'block';
  btn.textContent = `Upload ${selectedFiles.length} file${selectedFiles.length > 1 ? 's' : ''} →`;
  list.innerHTML = selectedFiles.map((f, i) => `
    <div style="background:var(--surface); border:1px solid var(--border); border-radius:10px; padding:14px 18px; margin-bottom:10px; display:flex; align-items:center; justify-content:space-between;">
      <div>
        <div style="font-weight:700; margin-bottom:4px;">📄 ${f.name}</div>
        <div style="font-family:var(--mono); font-size:12px; color:var(--muted);">${formatSize(f.size)}</div>
      </div>
      <button onclick="removeFile(${i})" style="background:transparent; border:1px solid var(--border); border-radius:6px; padding:6px 12px; color:var(--muted); cursor:pointer; font-family:var(--sans); font-size:12px;">Remove</button>
    </div>
  `).join('');
}

function removeFile(index) {
  selectedFiles.splice(index, 1);
  renderSelectedFiles();
}

async function uploadAllFiles() {
  if (selectedFiles.length === 0) return;
  const comment = document.getElementById('upload-comment').value;
  const btn = document.getElementById('upload-submit-btn');
  btn.innerHTML = '<span class="spinner"></span> Uploading...';
  btn.disabled = true;

  const results = [];
  for (const file of selectedFiles) {
    const form = new FormData();
    form.append('file', file);
    form.append('comment', comment);
    try {
      const res = await fetch('/api/files/upload', {
        method: 'POST',
        headers: { 'Authorization': 'Bearer ' + getToken() },
        body: form
      });
      let data = {};
      try { data = await res.json(); } catch(e) {}

      if (res.ok) {
        results.push({
          name: file.name, size: file.size, status: data.status,
          version: data.version, duplicateOf: data.duplicate_of,
          message: data.message, ok: true
        });
      } else {
        let reason = data.error || res.statusText || 'unknown error';
        if (res.status === 413) reason = `file too large (${formatSize(file.size)})`;
        if (res.status === 401) {
          reason = 'session expired — please login again';
          setTimeout(() => logout(), 1500);
        }
        results.push({
          name: file.name, size: file.size, status: 'failed',
          code: res.status, message: reason, ok: false
        });
      }
    } catch(e) {
      results.push({
        name: file.name, size: file.size, status: 'failed',
        message: 'network error: ' + e.message, ok: false
      });
    }
  }

  showUploadReport(results);

  selectedFiles = [];
  document.getElementById('upload-comment').value = '';
  btn.disabled = false;
  btn.textContent = 'Upload →';
  renderSelectedFiles();
}

function statusIcon(status) {
  const icons = {
    created: { icon: '✓', color: 'var(--success)', label: 'NEW' },
    new_version: { icon: '⟳', color: 'var(--accent)', label: 'UPDATED' },
    content_exists: { icon: 'ℹ', color: '#60a5fa', label: 'DEDUPLICATED' },
    duplicate: { icon: '⚠', color: 'var(--warning, #fbbf24)', label: 'DUPLICATE' },
    conflict: { icon: '⚡', color: '#f59e0b', label: 'CONFLICT' },
    failed: { icon: '✗', color: 'var(--danger)', label: 'FAILED' }
  };
  return icons[status] || icons.failed;
}

function showUploadReport(results) {
  const failedCount = results.filter(r => !r.ok).length;
  const list = results.map(r => {
    const s = statusIcon(r.status);
    let detailText = '';
    if (r.status === 'created') detailText = `Uploaded as version 1`;
    else if (r.status === 'new_version') detailText = `Uploaded as version ${r.version}`;
    else if (r.status === 'duplicate') detailText = `File already exists with identical content — no upload`;
    else if (r.status === 'content_exists') detailText = `Identical to "${r.duplicateOf}" — content not duplicated on disk`;
    else if (r.status === 'failed') detailText = (r.code ? `HTTP ${r.code} — ` : '') + r.message;

    return `
      <div style="background:var(--surface2); border:1px solid var(--border); border-left:3px solid ${s.color}; border-radius:8px; padding:14px 16px; margin-bottom:10px;">
        <div style="display:flex; align-items:center; justify-content:space-between; margin-bottom:6px;">
          <div style="font-weight:700; font-size:14px;">${s.icon}&nbsp;&nbsp;${r.name}</div>
          <span style="font-family:var(--mono); font-size:10px; background:${s.color}22; color:${s.color}; padding:3px 8px; border-radius:4px; font-weight:700;">${s.label}</span>
        </div>
        <div style="font-family:var(--mono); font-size:11px; color:var(--muted); margin-bottom:4px;">${formatSize(r.size)}</div>
        <div style="font-size:12px; color:var(--muted);">${detailText}</div>
      </div>
    `;
  }).join('');

  document.getElementById('modal-file-name').textContent = 'Upload Report';
  document.getElementById('history-list').innerHTML = `
    <div style="margin-bottom:16px; color:var(--muted); font-family:var(--mono); font-size:12px;">
      ${results.length} file(s) processed${failedCount ? `, ${failedCount} failed` : ''}
    </div>
    ${list}
    <button onclick="closeModal(); showSection('files');" class="btn-primary" style="margin-top:12px; width:auto; padding:12px 24px;">
      Go to Files →
    </button>
  `;
  document.getElementById('history-modal').classList.add('open');
}

// ── DELETE ──
async function deleteFile(fileId) {
  if (!confirm('Delete this file?')) return;
  try {
    const res = await fetch('/api/files/' + fileId, {
      method: 'DELETE',
      headers: { 'Authorization': 'Bearer ' + getToken() }
    });
    if (res.ok) {
      showToast('File deleted', 'success');
      // Reload the current view's file list
      if (typeof currentTeamId !== 'undefined' && currentTeamId &&
          document.getElementById('section-team-view').style.display !== 'none') {
        loadTeamFiles(currentTeamId);
      } else {
        loadFiles();
      }
    } else {
      showToast('Delete failed', 'error');
    }
  } catch (e) {
    showToast('Delete failed', 'error');
  }
}

// ── DOWNLOAD ──
async function downloadFile(fileId, filename) {
  try {
    const res = await fetch('/api/files/' + fileId, {
      headers: { 'Authorization': 'Bearer ' + getToken() }
    });
    const data = await res.json();
    if (!res.ok) { showToast('Download failed', 'error'); return; }
    const blob = new Blob([data.content]);
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = filename;
    a.click();
  } catch(e) { showToast('Download failed', 'error'); }
}

// ── HISTORY ──
async function showHistory(fileId, filename) {
  currentFileId = fileId;
  document.getElementById('modal-file-name').textContent = filename;
  document.getElementById('history-list').innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px">Loading...</div>';
  document.getElementById('history-modal').classList.add('open');
  try {
    const res = await fetch('/api/files/' + fileId + '/history', {
      headers: { 'Authorization': 'Bearer ' + getToken() }
    });
    const data = await res.json();
    const versions = data.versions || [];
    if (versions.length === 0) {
      document.getElementById('history-list').innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px">No versions found</div>';
      return;
    }
    document.getElementById('history-list').innerHTML = versions.map(v => `
      <div class="version-item">
        <div class="version-info">
          <div class="version-num">Version ${v.version_num}</div>
          <div class="version-date">${v.created_at || 'unknown date'}</div>
          <div class="version-comment">${v.comment || 'no comment'}</div>
        </div>
        <button class="btn-revert" onclick="revertFile(${v.version_num})">Revert</button>
      </div>
    `).join('');
  } catch(e) {
    document.getElementById('history-list').innerHTML = '<div style="color:var(--danger)">Failed to load history</div>';
  }
}

async function revertFile(versionNum) {
  if (!confirm(`Revert to version ${versionNum}?`)) return;
  try {
    const res = await fetch('/api/files/' + currentFileId + '/revert', {
      method: 'POST',
      headers: { 'Authorization': 'Bearer ' + getToken(), 'Content-Type': 'application/json' },
      body: JSON.stringify({ version_num: versionNum })
    });
    if (res.ok) { showToast(`Reverted to v${versionNum}`, 'success'); closeModal(); reloadCurrentFilesView(); }
    else showToast('Revert failed', 'error');
  } catch(e) { showToast('Revert failed', 'error'); }
}

// ── SHARED WITH ME ──
async function loadShared() {
  const grid = document.getElementById('shared-grid');
  const empty = document.getElementById('shared-empty');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px">Loading...</div>';
  try {
    const data = await apiGet('/api/files/shared');
    const files = data.files || [];
    document.getElementById('shared-count').textContent = files.length ? `(${files.length})` : '';
    if (files.length === 0) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }
    empty.style.display = 'none';
    grid.innerHTML = files.map(f => {
      const perms = [];
      if (f.can_read)   perms.push('read');
      if (f.can_write)  perms.push('write');
      if (f.can_delete) perms.push('delete');
      if (f.can_share)  perms.push('share');

      const downloadBtn = f.can_read
        ? `<button class="btn-sm" onclick="downloadFile('${f.file_id}','${f.filename}')">Download</button>`
        : '';
      const historyBtn = f.can_read
        ? `<button class="btn-sm" onclick="showHistory('${f.file_id}','${f.filename}')">History</button>`
        : '';
      const deleteBtn = f.can_delete
        ? `<button class="btn-sm danger" onclick="deleteFile('${f.file_id}')">Delete</button>`
        : '';

      return `
       <div class="file-card" onclick="openFileDetails('${f.file_id}','${f.filename}')" style="cursor:pointer;">
          <div class="file-icon">${getFileIcon(f.filename)}</div>
          <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
            <div class="file-name">${f.filename}</div>
            <span class="file-version">v${f.version}</span>
          </div>
          <div class="file-meta">
            <span>${formatSize(f.size)}</span>
            <span>by ${f.owner_name}</span>
          </div>
          <div style="display:flex;gap:6px;margin-top:8px;flex-wrap:wrap;">
            ${perms.map(p => `<span style="background:rgba(108,99,255,0.15);color:var(--accent);padding:2px 8px;border-radius:4px;font-size:10px;font-family:var(--mono);font-weight:700;">${p}</span>`).join('')}
          </div>
          <div class="file-actions">
            ${historyBtn}
            ${downloadBtn}
            ${deleteBtn}
          </div>
        </div>
      `;
    }).join('');
  } catch(e) {
    grid.innerHTML = `<div style="color:var(--danger);font-family:var(--mono);font-size:13px;padding:20px">Failed to load: ${e.message}</div>`;
  }
}