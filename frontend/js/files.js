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
    const res = await apiFetch('/api/v1/files/', {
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
          <span class="file-version">v${f.version != null ? f.version : 0}</span>
        </div>
        <div class="file-meta">
          <span>${formatSize(f.size)}</span>
        </div>
        <div class="file-actions">
          <button class="btn-icon" data-tooltip="Download" onclick="downloadFile('${f.file_id}','${f.filename}')">${icon('download')}</button>
          <button class="btn-icon danger" data-tooltip="Delete" onclick="deleteFile('${f.file_id}')">${icon('trash')}</button>
        </div>
      </div>
    `).join('');
  } catch(e) {
    grid.innerHTML = '<div style="color:var(--danger);font-family:var(--mono);font-size:13px;padding:20px">Failed to load files</div>';
  }
}

const MAX_UPLOAD_BYTES = 100 * 1024 * 1024; // 100 MB

// ── UPLOAD ──
function handleFileSelect(input) {
  selectedFiles = Array.from(input.files);
  input.value = '';

  // Проверяем каждый файл на превышение лимита до загрузки
  const oversized = selectedFiles.filter(f => f.size > MAX_UPLOAD_BYTES);
  if (oversized.length > 0) {
    const names = oversized.map(f => `${f.name} (${formatSize(f.size)})`).join(', ');
    showToast(`File too large: ${names}. Max size is 100 MB.`, 'error');
    selectedFiles = selectedFiles.filter(f => f.size <= MAX_UPLOAD_BYTES);
  }

  // Предупреждение для файлов >50MB
  const largeFiles = selectedFiles.filter(f => f.size > 50 * 1024 * 1024);
  if (largeFiles.length > 0) {
    const names = largeFiles.map(f => f.name).join(', ');
    showToast(`Large file(s): ${names} (over 50 MB). Upload may take a while.`, 'warning');
  }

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
  list.innerHTML = selectedFiles.map((f, i) => {
    const isLarge = f.size > 50 * 1024 * 1024;
    return `
      <div style="background:var(--surface); border:1px solid var(--border); border-radius:10px; padding:14px 18px; margin-bottom:10px; display:flex; align-items:center; justify-content:space-between;">
        <div>
          <div style="font-weight:700; margin-bottom:4px;">📄 ${f.name}</div>
          <div style="font-family:var(--mono); font-size:12px; color:var(--muted);">${formatSize(f.size)}${isLarge ? ' ⚠️ large file' : ''}</div>
        </div>
        <button onclick="removeFile(${i})" style="background:transparent; border:1px solid var(--border); border-radius:6px; padding:6px 12px; color:var(--muted); cursor:pointer; font-family:var(--sans); font-size:12px;">Remove</button>
      </div>
    `;
  }).join('');
}

function removeFile(index) {
  selectedFiles.splice(index, 1);
  renderSelectedFiles();
}

let uploadResumeQueue = []; // для дозагрузки

async function uploadAllFiles() {
  if (selectedFiles.length === 0) return;
  const comment = document.getElementById('upload-comment').value;
  const btn = document.getElementById('upload-submit-btn');
  btn.disabled = true;

  // Прогресс-бар
  showUploadProgress(0, selectedFiles.length, '');

  const results = [];
  uploadResumeQueue = [];

  for (let i = 0; i < selectedFiles.length; i++) {
    const file = selectedFiles[i];
    const form = new FormData();
    form.append('file', file);
    form.append('comment', comment);

    // Обновляем прогресс — какой файл сейчас
    const fileIdx = i;
    updateUploadProgress(fileIdx, selectedFiles.length, file.name);

    try {
      const xhr = new XMLHttpRequest();
      const result = await new Promise((resolve) => {
        xhr.upload.onprogress = (e) => {
          if (e.lengthComputable) {
            const pct = Math.round((e.loaded / e.total) * 100);
            updateUploadProgress(fileIdx, selectedFiles.length, file.name, pct);
          }
        };
        xhr.onload = () => {
          let data = {};
          try { data = JSON.parse(xhr.responseText); } catch(e) {}
          const ok = xhr.status >= 200 && xhr.status < 300;
          if (!ok) {
            let reason = data.error || xhr.statusText || 'unknown error';
            if (xhr.status === 413) reason = `file too large (${formatSize(file.size)}) — max 100 MB`;
            if (xhr.status === 401) { reason = 'session expired — please login again'; setTimeout(() => logout(), 1500); }
            resolve({ name: file.name, size: file.size, status: 'failed', code: xhr.status, message: reason, ok: false });
          } else {
            resolve({
              name: file.name, size: file.size, status: data.status,
              version: data.version, duplicateOf: data.duplicate_of,
              message: data.message, ok: true
            });
          }
        };
        xhr.onerror = () => {
          // Ошибка сети — добавляем в очередь дозагрузки
          uploadResumeQueue.push(file);
          resolve({ name: file.name, size: file.size, status: 'failed',
            message: 'Network error — will retry', ok: false, retryable: true });
        };
        xhr.ontimeout = () => {
          uploadResumeQueue.push(file);
          resolve({ name: file.name, size: file.size, status: 'failed',
            message: 'Upload timed out — will retry', ok: false, retryable: true });
        };
        xhr.open('POST', '/api/v1/files/upload');
        xhr.setRequestHeader('Authorization', 'Bearer ' + getToken());
        xhr.timeout = 300000; // 5 min timeout
        xhr.send(form);
      });
      results.push(result);
    } catch(e) {
      results.push({ name: file.name, size: file.size, status: 'failed',
        message: 'Upload error: ' + e.message, ok: false });
    }
  }

  document.getElementById('upload-progress-container').style.display = 'none';
  showUploadReport(results);

  // Если есть файлы для дозагрузки — показываем кнопку
  if (uploadResumeQueue.length > 0) {
    setTimeout(() => {
      showToast(`${uploadResumeQueue.length} file(s) failed. Check Upload Report to retry.`, 'warning');
    }, 500);
  }

  selectedFiles = [];
  document.getElementById('upload-comment').value = '';
  btn.disabled = false;
  btn.innerHTML = 'Upload →';
  renderSelectedFiles();
}

function retryFailedUploads() {
  if (uploadResumeQueue.length === 0) return;
  selectedFiles = [...uploadResumeQueue];
  uploadResumeQueue = [];
  document.getElementById('history-modal').classList.remove('open');
  showSection('upload');
  uploadAllFiles();
}

function showUploadProgress(current, total, fileName, pct) {
  const container = document.getElementById('upload-progress-container');
  const bar = document.getElementById('upload-progress-bar');
  const label = document.getElementById('upload-progress-label');
  container.style.display = 'block';
  const overall = total > 0 ? Math.round((current / total) * 100) : 0;
  const width = pct !== undefined ? Math.round((current + pct/100) / total * 100) : overall;
  bar.style.width = Math.min(width, 100) + '%';
  label.textContent = fileName
    ? `Uploading ${fileName} (${current+1}/${total})${pct !== undefined ? ' — ' + pct + '%' : '...'}`
    : `Preparing upload (${current}/${total})...`;
}

function updateUploadProgress(current, total, fileName, pct) {
  showUploadProgress(current, total, fileName, pct);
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
    <div style="display:flex; gap:10px; margin-top:12px;">
      ${uploadResumeQueue.length > 0 ? `<button onclick="retryFailedUploads()" class="btn-primary" style="width:auto; padding:12px 24px;">
        Retry ${uploadResumeQueue.length} failed →</button>` : ''}
      <button onclick="closeModal(); showSection('files');" class="btn-secondary" style="width:auto; padding:12px 24px;">
        Go to Files
      </button>
    </div>
  `;
  document.getElementById('history-modal').classList.add('open');
}

// ── DELETE ──
function deleteFile(fileId) {
  showConfirmModal('Delete file', 'Are you sure you want to delete this file? This action cannot be undone.', async () => {
    try {
      const res = await apiFetch("/api/v1/files/" + fileId, {
        method: 'DELETE',
        headers: { 'Authorization': 'Bearer ' + getToken() }
      });
      if (res.ok) {
        showToast('File deleted', 'success');
        // Закрываем FileDetails, если он открыт для этого файла
        if (currentFileDetailsId === fileId) {
          closeFileDetailsModal();
        }
        // Reload the current view's file list
        if (typeof currentTeamId !== 'undefined' && currentTeamId &&
            document.getElementById('section-team-view').style.display !== 'none') {
          loadTeamFiles(currentTeamId);
        } else {
          loadFiles();
        }
      } else {
        const data = await res.json().catch(() => ({}));
        showToast(data.error || 'Delete failed', 'error');
      }
    } catch (e) {
      showToast('Delete failed', 'error');
    }
  });
}

// ── DOWNLOAD ──
async function downloadFile(fileId, filename) {
  try {
    const res = await apiFetch("/api/v1/files/" + fileId, {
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
    const res = await apiFetch("/api/v1/files/" + fileId + '/history', {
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
  showConfirmModal('Revert version', `Revert to version ${versionNum}?`, async () => {
    try {
      const res = await apiFetch("/api/v1/files/" + currentFileId + '/revert', {
        method: 'POST',
        headers: { 'Authorization': 'Bearer ' + getToken(), 'Content-Type': 'application/json' },
        body: JSON.stringify({ version_num: versionNum })
      });
      if (res.ok) { showToast(`Reverted to v${versionNum}`, 'success'); closeModal(); reloadCurrentFilesView(); }
      else showToast('Revert failed', 'error');
    } catch(e) { showToast('Revert failed', 'error'); }
  });
}

// ── SHARED WITH ME ──
async function loadShared() {
  const grid = document.getElementById('shared-grid');
  const empty = document.getElementById('shared-empty');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px">Loading...</div>';
  try {
    const data = await apiGet('/api/v1/files/shared');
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
        ? `<button class="btn-icon" data-tooltip="Download" onclick="downloadFile('${f.file_id}','${f.filename}')">${icon('download')}</button>`
        : '';
      const deleteBtn = f.can_delete
        ? `<button class="btn-icon danger" data-tooltip="Delete" onclick="deleteFile('${f.file_id}')">${icon('trash')}</button>`
        : '';

      return `
       <div class="file-card" onclick="openFileDetails('${f.file_id}','${f.filename}')" style="cursor:pointer;">
          <div class="file-icon">${getFileIcon(f.filename)}</div>
          <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
            <div class="file-name">${f.filename}</div>
            <span class="file-version">v${f.version != null ? f.version : 0}</span>
          </div>
          <div class="file-meta">
            <span>${formatSize(f.size)}</span>
            <span>by ${f.owner_name}</span>
          </div>
          <div style="display:flex;gap:6px;margin-top:8px;flex-wrap:wrap;">
            ${perms.map(p => `<span style="background:rgba(108,99,255,0.15);color:var(--accent);padding:2px 8px;border-radius:4px;font-size:10px;font-family:var(--mono);font-weight:700;">${p}</span>`).join('')}
          </div>
          <div class="file-actions">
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