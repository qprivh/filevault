// ============ CONFLICTS ============

let currentConflictId = '';
let currentConflictData = null;
let currentVersionContent = '';

async function loadConflicts() {
  const grid = document.getElementById('conflicts-grid');
  const empty = document.getElementById('conflicts-empty');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px">Loading...</div>';

  try {
    const conflicts = await apiGet('/api/v1/conflicts') || [];
    document.getElementById('conflicts-count').textContent = conflicts.length ? `(${conflicts.length})` : '';

    if (!conflicts.length) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }
    empty.style.display = 'none';

    grid.innerHTML = conflicts.map(c => {
      const colors = {
        detected:  { bg:'rgba(245,158,11,0.15)', fg:'#f59e0b', label:'DETECTED' },
        resolved:  { bg:'rgba(74,222,128,0.15)', fg:'var(--success)', label:'RESOLVED' },
        abandoned: { bg:'rgba(107,107,128,0.15)', fg:'var(--muted)', label:'ABANDONED' }
      };
      const s = colors[c.status] || colors.detected;
      const actionBtn = c.status === 'detected'
        ? `<button class="btn-sm" onclick="openConflictModal('${c.id}')">Resolve</button>`
        : `<button class="btn-sm" disabled style="opacity:0.5;cursor:not-allowed;">Closed</button>`;

      return `
        <div class="file-card">
          <div class="file-icon">⚡</div>
          <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
            <div class="file-name">Conflict #${c.id.substring(0,8)}</div>
            <span style="background:${s.bg};color:${s.fg};padding:3px 8px;border-radius:4px;font-size:10px;font-family:var(--mono);font-weight:700;">${s.label}</span>
          </div>
          <div class="file-meta"><span>v${c.based_on_version} → v${c.current_version}</span></div>
          ${c.resolution ? `<div style="margin-top:6px;font-size:11px;color:var(--muted);">Resolution: <strong style="color:var(--text);">${c.resolution}</strong></div>` : ''}
          <div class="file-actions">${actionBtn}</div>
        </div>
      `;
    }).join('');
  } catch (e) {
    grid.innerHTML = `<div style="color:var(--danger);font-family:var(--mono);font-size:13px;padding:20px">Failed to load: ${e.message}</div>`;
  }
}

async function openConflictModal(conflictId) {
  currentConflictId = conflictId;
  currentConflictData = null;
  currentVersionContent = '';

  document.getElementById('conflict-modal-body').innerHTML =
    '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;">Loading conflict...</div>';
  document.getElementById('conflict-modal').classList.add('open');

  try {
    const data = await apiGet('/api/v1/conflicts/' + conflictId);
    currentConflictData = data;
    const c = data.conflict;
    const myContent = data.content || '';

    // Try to fetch current server-side content
    try {
      const fileRes = await apiFetch("/api/v1/files/" + c.file_id, {
        headers: { 'Authorization': 'Bearer ' + getToken() }
      });
      if (fileRes.ok) currentVersionContent = await fileRes.text();
    } catch (_) { /* ignore — maybe binary */ }

    renderConflictUI(c, myContent, currentVersionContent);
  } catch (e) {
    document.getElementById('conflict-modal-body').innerHTML =
      `<div style="color:var(--danger);">Failed to load: ${e.message}</div>`;
  }
}

function renderConflictUI(c, myContent, theirContent) {
  let diffHtml = '';
  try {
    if (typeof Diff !== 'undefined' && typeof Diff2Html !== 'undefined') {
      const unified = Diff.createTwoFilesPatch(
        'current (v' + c.current_version + ')',
        'mine (uploaded)',
        theirContent || '',
        myContent || '',
        '', '',
        { context: 3 }
      );
      diffHtml = Diff2Html.html(unified, {
        drawFileList: false,
        matching: 'lines',
        outputFormat: 'side-by-side',
      });
    }
  } catch (e) {
    diffHtml = `<div style="color:var(--danger);">Could not render diff: ${e.message}</div>`;
  }
  if (!diffHtml) {
    diffHtml = '<div style="color:var(--muted);font-style:italic;padding:14px;">Binary or empty content — no visual diff available.</div>';
  }

  document.getElementById('conflict-modal-body').innerHTML = `
    <div class="conflict-versions-bar">
      <span><span class="conflict-version-label">You based on</span> <strong>v${c.based_on_version}</strong></span>
      <span class="conflict-arrow">→</span>
      <span><span class="conflict-version-label">Server is at</span> <strong>v${c.current_version}</strong></span>
    </div>

    <div id="conflict-diff">${diffHtml}</div>

    <div class="conflict-actions-row">
      <button class="conflict-action" onclick="resolveConflict('keep_mine')">
        <span class="conflict-action-icon">⤴</span>
        <span class="conflict-action-text">
          <span class="conflict-action-title">Keep mine</span>
          <span class="conflict-action-desc">use my upload</span>
        </span>
      </button>
      <button class="conflict-action" onclick="resolveConflict('keep_theirs')">
        <span class="conflict-action-icon">⤵</span>
        <span class="conflict-action-text">
          <span class="conflict-action-title">Keep server</span>
          <span class="conflict-action-desc">keep v${c.current_version}</span>
        </span>
      </button>
      <button class="conflict-action" onclick="openMergeUI()">
        <span class="conflict-action-icon">⇄</span>
        <span class="conflict-action-text">
          <span class="conflict-action-title">Merge</span>
          <span class="conflict-action-desc">edit yourself</span>
        </span>
      </button>
      <button class="conflict-action conflict-abandon" onclick="abandonConflict()">
        <span class="conflict-action-icon">✕</span>
        <span class="conflict-action-text">
          <span class="conflict-action-title">Abandon</span>
          <span class="conflict-action-desc">lose upload</span>
        </span>
      </button>
    </div>
  `;
}

async function resolveConflict(resolution) {
  showConfirmModal('Resolve conflict', `Resolve as "${resolution}"?`, async () => {
    try {
      await apiPost('/api/v1/conflicts/' + currentConflictId + '/resolve', { resolution });
      showToast(`Resolved: ${resolution}`, 'success');
      closeConflictModal();
      loadConflicts();
    } catch (e) {
      showToast(e.message, 'error');
    }
  });
}

function openMergeUI() {
  const myContent     = currentConflictData?.content || '';
  const theirContent  = currentVersionContent || '';
  // Start from server's current — user edits to incorporate their changes
  const startContent = theirContent || myContent;

  document.getElementById('conflict-modal-body').innerHTML = `
    <button class="back-btn" onclick="openConflictModal('${currentConflictId}')" style="margin-bottom:14px;">← Back</button>
    <div class="settings-block-title" style="margin-bottom:10px;">Manual merge</div>
    <div style="font-family:var(--mono);font-size:12px;color:var(--muted);margin-bottom:14px;">
      Edit the content below to produce the final merged version. Reference panels show both sides.
    </div>

    <div style="display:grid;grid-template-columns:1fr 1fr;gap:10px;margin-bottom:14px;">
      <div>
        <div style="font-size:11px;font-family:var(--mono);color:var(--muted);text-transform:uppercase;margin-bottom:6px;">Server version</div>
        <pre style="background:var(--bg);border:1px solid var(--border);border-radius:8px;padding:10px;max-height:160px;overflow:auto;font-family:var(--mono);font-size:11px;color:var(--text);white-space:pre-wrap;">${escapeHtml(theirContent) || '<i style="color:var(--muted);">[binary or empty]</i>'}</pre>
      </div>
      <div>
        <div style="font-size:11px;font-family:var(--mono);color:var(--muted);text-transform:uppercase;margin-bottom:6px;">Your upload</div>
        <pre style="background:var(--bg);border:1px solid var(--border);border-radius:8px;padding:10px;max-height:160px;overflow:auto;font-family:var(--mono);font-size:11px;color:var(--text);white-space:pre-wrap;">${escapeHtml(myContent) || '<i style="color:var(--muted);">[empty]</i>'}</pre>
      </div>
    </div>

    <div class="settings-block-title" style="margin-bottom:8px;">Final merged content</div>
    <textarea id="merged-content" rows="14" style="width:100%;background:var(--bg);border:1px solid var(--border);border-radius:8px;padding:12px;color:var(--text);font-family:var(--mono);font-size:12px;outline:none;resize:vertical;">${escapeHtml(startContent)}</textarea>

    <button class="btn-primary" style="margin-top:12px;width:auto;min-width:180px;" onclick="submitMerge()">Submit Merge</button>
  `;
}

async function submitMerge() {
  const content = document.getElementById('merged-content').value;
  if (!content.trim()) { showToast('Merged content cannot be empty', 'error'); return; }
  try {
    await apiPost('/api/v1/conflicts/' + currentConflictId + '/resolve', {
      resolution: 'merged',
      merged_content: content,
    });
    showToast('Conflict merged!', 'success');
    closeConflictModal();
    loadConflicts();
  } catch (e) {
    showToast(e.message, 'error');
  }
}

async function abandonConflict() {
  showConfirmModal('Abandon conflict', 'Abandon this conflict? Your upload will be lost.', async () => {
    try {
      await apiPost('/api/v1/conflicts/' + currentConflictId + '/abandon', {});
      showToast('Conflict abandoned', 'success');
      closeConflictModal();
      loadConflicts();
    } catch (e) {
      showToast(e.message, 'error');
    }
  });
}

function escapeHtml(str) {
  if (!str) return '';
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}