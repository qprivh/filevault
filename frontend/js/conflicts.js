// ============ CONFLICTS ============

let currentConflictId = '';

async function loadConflicts() {
  const grid = document.getElementById('conflicts-grid');
  const empty = document.getElementById('conflicts-empty');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px">Loading...</div>';

  try {
    const conflicts = await apiGet('/api/conflicts') || [];
    document.getElementById('conflicts-count').textContent = conflicts.length ? `(${conflicts.length})` : '';

    if (conflicts.length === 0) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }
    empty.style.display = 'none';

    grid.innerHTML = conflicts.map(c => {
      const statusColors = {
        detected:  { bg: 'rgba(245,158,11,0.15)', fg: '#f59e0b', label: 'DETECTED' },
        resolved:  { bg: 'rgba(74,222,128,0.15)', fg: 'var(--success)', label: 'RESOLVED' },
        abandoned: { bg: 'rgba(107,107,128,0.15)', fg: 'var(--muted)', label: 'ABANDONED' }
      };
      const s = statusColors[c.status] || statusColors.detected;

      const actionBtn = c.status === 'detected'
        ? `<button class="btn-sm" onclick="openConflictModal('${c.id}')">Resolve</button>`
        : `<button class="btn-sm" disabled style="opacity:0.5;cursor:not-allowed;">Closed</button>`;

      return `
        <div class="file-card">
          <div class="file-icon">⚡</div>
          <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
            <div class="file-name">Conflict #${c.id.substring(0, 8)}</div>
            <span style="background:${s.bg};color:${s.fg};padding:3px 8px;border-radius:4px;font-size:10px;font-family:var(--mono);font-weight:700;">${s.label}</span>
          </div>
          <div class="file-meta">
            <span>v${c.based_on_version} → v${c.current_version}</span>
          </div>
          <div style="font-family:var(--mono);font-size:11px;color:var(--muted);margin-top:8px;">
            File: ${c.file_id.substring(0, 12)}...
          </div>
          ${c.resolution ? `<div style="margin-top:6px;font-size:11px;color:var(--muted);">Resolution: <strong style="color:var(--text);">${c.resolution}</strong></div>` : ''}
          <div class="file-actions">
            ${actionBtn}
          </div>
        </div>
      `;
    }).join('');
  } catch(e) {
    grid.innerHTML = `<div style="color:var(--danger);font-family:var(--mono);font-size:13px;padding:20px">Failed to load: ${e.message}</div>`;
  }
}

async function openConflictModal(conflictId) {
  currentConflictId = conflictId;
  document.getElementById('conflict-modal-body').innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;">Loading conflict details...</div>';
  document.getElementById('conflict-modal').classList.add('open');

  try {
    const data = await apiGet('/api/conflicts/' + conflictId);
    const c = data.conflict;
    const myContent = data.content || '';

    document.getElementById('conflict-modal-body').innerHTML = `
      <div style="margin-bottom:20px;">
        <div style="font-family:var(--mono);font-size:12px;color:var(--muted);">Conflict ID</div>
        <div style="font-family:var(--mono);font-size:13px;">${c.id}</div>
      </div>

      <div style="display:flex;gap:14px;margin-bottom:20px;">
        <div style="flex:1;background:var(--surface2);border:1px solid var(--border);border-radius:8px;padding:14px;">
          <div style="font-size:11px;font-family:var(--mono);color:var(--muted);text-transform:uppercase;margin-bottom:4px;">Based on</div>
          <div style="font-size:24px;font-weight:800;color:var(--accent);">v${c.based_on_version}</div>
        </div>
        <div style="flex:1;background:var(--surface2);border:1px solid var(--border);border-radius:8px;padding:14px;">
          <div style="font-size:11px;font-family:var(--mono);color:var(--muted);text-transform:uppercase;margin-bottom:4px;">Current</div>
          <div style="font-size:24px;font-weight:800;color:var(--accent2);">v${c.current_version}</div>
        </div>
      </div>

      <div style="margin-bottom:14px;">
        <div style="font-size:13px;font-weight:700;color:var(--muted);text-transform:uppercase;letter-spacing:0.5px;margin-bottom:8px;">Your version (conflicting)</div>
        <pre style="background:var(--bg);border:1px solid var(--border);border-radius:8px;padding:14px;max-height:200px;overflow:auto;font-family:var(--mono);font-size:12px;color:var(--text);white-space:pre-wrap;word-break:break-word;">${escapeHtml(myContent) || '<i style="color:var(--muted);">[binary or empty content]</i>'}</pre>
      </div>

      <div style="margin-top:24px;padding-top:20px;border-top:1px solid var(--border);">
        <div style="font-size:14px;font-weight:700;margin-bottom:12px;color:var(--muted);text-transform:uppercase;letter-spacing:0.5px;">Choose Resolution</div>

        <div style="display:flex;flex-direction:column;gap:10px;margin-bottom:18px;">
          <button class="btn-revert" style="text-align:left;padding:12px 16px;" onclick="resolveConflict('keep_mine')">
            <div style="font-weight:700;margin-bottom:4px;">⤴ Keep My Version</div>
            <div style="font-size:11px;color:var(--muted);font-weight:400;">Discard their changes, use what I uploaded</div>
          </button>

          <button class="btn-revert" style="text-align:left;padding:12px 16px;" onclick="resolveConflict('keep_theirs')">
            <div style="font-weight:700;margin-bottom:4px;">⤵ Keep Their Version</div>
            <div style="font-size:11px;color:var(--muted);font-weight:400;">Discard my changes, use the current version</div>
          </button>

          <button class="btn-revert" style="text-align:left;padding:12px 16px;" onclick="openMergeUI()">
            <div style="font-weight:700;margin-bottom:4px;">⇄ Merge Manually</div>
            <div style="font-size:11px;color:var(--muted);font-weight:400;">Edit the merged version yourself</div>
          </button>
        </div>

        <button class="btn-sm danger" style="width:100%;padding:10px;" onclick="abandonConflict()">
          Abandon this conflict (give up)
        </button>
      </div>
    `;
  } catch(e) {
    document.getElementById('conflict-modal-body').innerHTML = `<div style="color:var(--danger);">Failed to load: ${e.message}</div>`;
  }
}

async function resolveConflict(resolution) {
  if (!confirm(`Resolve as "${resolution}"?`)) return;
  try {
    await apiPost('/api/conflicts/' + currentConflictId + '/resolve', { resolution });
    showToast(`Resolved: ${resolution}`, 'success');
    closeConflictModal();
    loadConflicts();
  } catch(e) {
    showToast(e.message, 'error');
  }
}

function openMergeUI() {
  document.getElementById('conflict-modal-body').innerHTML += `
    <div id="merge-ui" style="margin-top:20px;padding-top:20px;border-top:1px solid var(--border);">
      <div style="font-size:13px;font-weight:700;color:var(--muted);text-transform:uppercase;margin-bottom:8px;">Enter merged content</div>
      <textarea id="merged-content" rows="8" style="width:100%;background:var(--bg);border:1px solid var(--border);border-radius:8px;padding:12px;color:var(--text);font-family:var(--mono);font-size:12px;outline:none;resize:vertical;"></textarea>
      <button class="btn-primary" style="margin-top:12px;" onclick="submitMerge()">Submit Merge</button>
    </div>
  `;
  document.getElementById('merge-ui').scrollIntoView({ behavior: 'smooth' });
}

async function submitMerge() {
  const content = document.getElementById('merged-content').value;
  if (!content.trim()) { showToast('Merged content cannot be empty', 'error'); return; }
  try {
    await apiPost('/api/conflicts/' + currentConflictId + '/resolve', {
      resolution: 'merged',
      merged_content: content
    });
    showToast('Conflict merged!', 'success');
    closeConflictModal();
    loadConflicts();
  } catch(e) {
    showToast(e.message, 'error');
  }
}

async function abandonConflict() {
  if (!confirm('Abandon this conflict? Your changes will be lost.')) return;
  try {
    await apiPost('/api/conflicts/' + currentConflictId + '/abandon', {});
    showToast('Conflict abandoned', 'success');
    closeConflictModal();
    loadConflicts();
  } catch(e) {
    showToast(e.message, 'error');
  }
}

function escapeHtml(str) {
  if (!str) return '';
  return str.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}