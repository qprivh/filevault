// === FileDetails Modal ===
let currentFileDetailsId = null;
let currentFileDetailsData = null;

async function openFileDetails(fileId, filename) {
  currentFileDetailsId = fileId;
  currentFileDetailsData = null;

  document.getElementById('fd-filename').textContent = filename;
  document.getElementById('fd-icon').textContent = getFileIcon(filename);
  document.getElementById('fd-meta').textContent = 'Loading...';

  // Reset to Overview tab
  switchFileDetailsTab('overview');
  document.getElementById('fd-overview').innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;">Loading...</div>';
  document.getElementById('fd-history').innerHTML = '';
  document.getElementById('fd-sharing').innerHTML = '';

  document.getElementById('filedetails-modal').classList.add('open');

  // Load overview metadata from history (it gives version, size, etc)
  try {
    const res = await fetch('/api/files/' + fileId + '/history', {
      headers: { 'Authorization': 'Bearer ' + getToken() }
    });
    if (!res.ok) throw new Error('Failed to load file metadata');
    const data = await res.json();
    const versions = data.versions || [];
    currentFileDetailsData = { filename, fileId, versions };

    const latest = versions.length ? versions[versions.length - 1] : null;
    const totalSize = latest ? (latest.size || latest.size_bytes || 0) : 0;
    const currentVersion = latest ? latest.version_num : 0;

    document.getElementById('fd-meta').innerHTML =
      `${formatSize(totalSize)} · v${currentVersion} · ${versions.length} version${versions.length === 1 ? '' : 's'}`;

    renderOverview(filename, versions);
  } catch (e) {
    document.getElementById('fd-overview').innerHTML =
      `<div style="color:var(--danger);">${e.message}</div>`;
  }
}

function closeFileDetailsModal() {
  document.getElementById('filedetails-modal').classList.remove('open');
}

function switchFileDetailsTab(tab) {
  document.getElementById('fd-tab-overview').classList.toggle('active', tab === 'overview');
  document.getElementById('fd-tab-history').classList.toggle('active',  tab === 'history');
  document.getElementById('fd-tab-sharing').classList.toggle('active',  tab === 'sharing');

  document.getElementById('fd-overview').style.display = tab === 'overview' ? '' : 'none';
  document.getElementById('fd-history').style.display  = tab === 'history'  ? '' : 'none';
  document.getElementById('fd-sharing').style.display  = tab === 'sharing'  ? '' : 'none';

  if (tab === 'history' && currentFileDetailsId) renderHistory();
  if (tab === 'sharing' && currentFileDetailsId) renderSharing();
}

function renderOverview(filename, versions) {
  if (!versions.length) {
    document.getElementById('fd-overview').innerHTML =
      '<div style="color:var(--muted);">No data available</div>';
    return;
  }
  const latest = versions[versions.length - 1];
  const first  = versions[0];
  document.getElementById('fd-overview').innerHTML = `
    <div class="fd-row">
      <div class="fd-row-label">Filename</div>
      <div class="fd-row-value">${filename}</div>
    </div>
    <div class="fd-row">
      <div class="fd-row-label">Current version</div>
      <div class="fd-row-value">v${latest.version_num}</div>
    </div>
    <div class="fd-row">
      <div class="fd-row-label">Size</div>
      <div class="fd-row-value">${formatSize(latest.size || latest.size_bytes || 0)}</div>
    </div>
    <div class="fd-row">
      <div class="fd-row-label">Versions</div>
      <div class="fd-row-value">${versions.length}</div>
    </div>
    <div class="fd-row">
      <div class="fd-row-label">Created</div>
      <div class="fd-row-value">${formatDate(first.created_at)}</div>
    </div>
    <div class="fd-row">
      <div class="fd-row-label">Updated</div>
      <div class="fd-row-value">${formatDate(latest.created_at)}</div>
    </div>
    ${latest.file_hash ? `
    <div class="fd-row">
      <div class="fd-row-label">SHA-256</div>
      <div class="fd-row-value" style="font-family:var(--mono); font-size:10px;">${latest.file_hash}</div>
    </div>` : ''}

    <div style="display:flex; gap:10px; margin-top:18px;">
      <button class="btn-primary" style="width:auto; min-width:200px;" onclick="updateFileFromOverview(${latest.version_num})">
        ⬆ Update file
      </button>
      <div style="font-family:var(--mono); font-size:11px; color:var(--muted); align-self:center;">
        Uploads new version based on v${latest.version_num} (with conflict detection)
      </div>
    </div>
  `;
}

function renderHistory() {
  const versions = (currentFileDetailsData && currentFileDetailsData.versions) || [];
  if (!versions.length) {
    document.getElementById('fd-history').innerHTML =
      '<div style="color:var(--muted);">No versions found</div>';
    return;
  }
  // Latest first
  const sorted = [...versions].reverse();
  document.getElementById('fd-history').innerHTML = sorted.map(v => `
    <div class="version-item">
      <div class="version-info">
        <div style="font-weight:600; color:var(--text); font-size:14px; margin-bottom:4px;">Version ${v.version_num}</div>
        <div style="font-family:var(--mono); font-size:11px; color:var(--muted);">
          ${formatDate(v.created_at)} · ${formatSize(v.size || v.size_bytes || 0)}
        </div>
        <div style="font-family:var(--mono); font-size:12px; color:var(--text); margin-top:4px;">
          ${v.comment || '<span style="color:var(--muted);">no comment</span>'}
        </div>
      </div>
      <button class="btn-icon" data-tooltip="Revert to this version" onclick="revertFile(${v.version_num})">↩</button>
    </div>
  `).join('');
}

async function renderSharing() {
  const container = document.getElementById('fd-sharing');
  container.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;">Loading...</div>';

  try {
    // Параллельно: permissions + teams
    const [perms, teamsResp] = await Promise.all([
      apiGet('/api/permissions/resource/' + currentFileDetailsId).catch(() => []),
      apiGet('/api/files/' + currentFileDetailsId + '/teams').catch(() => ({ teams: [] })),
    ]);

    const teams = (teamsResp && teamsResp.teams) || [];
    const permsList = perms || [];

    // Teams section
    let teamsSection = '';
    if (teams.length) {
      const teamRows = teams.map(t => `
        <div class="member-row" style="cursor:pointer;" onclick="closeFileDetailsModal(); openTeamView('${t.team_id}')">
          <div>
            <div style="font-weight:600;font-size:13px;">👥 ${t.team_name}</div>
            <div style="font-family:var(--mono);font-size:11px;color:var(--muted);">
              added ${formatDate(t.added_at)}${t.added_by ? ' by ' + t.added_by : ''}
            </div>
          </div>
          <div style="font-family:var(--mono);font-size:11px;color:var(--primary,#7c5cff);">view →</div>
        </div>
      `).join('');

      teamsSection = `
        <div class="settings-block" style="margin-bottom:14px;">
          <div class="settings-block-title">Shared in ${teams.length} team${teams.length === 1 ? '' : 's'}</div>
          ${teamRows}
        </div>
      `;
    }

    // Direct permissions section
    const peopleList = permsList.length ? permsList.map(p => `
      <div class="member-row">
        <div>
          <div style="font-weight:600;font-size:13px;">${p.username || p.user_id.substring(0,8)}</div>
          <div style="font-family:var(--mono);font-size:11px;color:var(--muted);">${p.email || ''}</div>
        </div>
        <div style="display:flex;gap:8px;align-items:center;font-family:var(--mono);font-size:11px;">
          ${p.perms?.can_read   ? '<span style="color:var(--muted);">read</span>' : ''}
          ${p.perms?.can_write  ? '<span style="color:var(--primary,#7c5cff);">write</span>' : ''}
          ${p.perms?.can_delete ? '<span style="color:#ff5c5c;">delete</span>' : ''}
          ${p.perms?.can_share  ? '<span style="color:#5cffa3;">share</span>' : ''}
          <button class="btn-icon danger" data-tooltip="Revoke" onclick="revokePermission('${p.user_id}')">🗑</button>
        </div>
      </div>
    `).join('') : '<div style="color:var(--muted);font-size:13px;">No direct shares</div>';

    container.innerHTML = `
      ${teamsSection}
      <div class="settings-block" style="margin-bottom:14px;">
        <div class="settings-block-title">People with direct access</div>
        ${peopleList}
      </div>
      <button class="btn-primary" onclick="openShareModal('${currentFileDetailsId}', currentFileDetailsData.filename)" style="width:auto;min-width:180px;">+ Share with user</button>
    `;
  } catch (e) {
    container.innerHTML = `<div style="color:var(--danger);">${e.message}</div>`;
  }
}

async function revokePermission(userId) {
  if (!confirm('Revoke access for this user?')) return;
  try {
    const res = await fetch(`/api/permissions?user=${userId}&resource=${currentFileDetailsId}`, {
      method: 'DELETE',
      headers: { 'Authorization': 'Bearer ' + getToken() }
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || 'Revoke failed');
    }
    showToast('Access revoked', 'success');
    renderSharing();
  } catch (e) {
    showToast(e.message, 'error');
  }
}

// Update file — upload new version with based_on_version=currentVersion
// If someone else updated meanwhile, server returns conflict → we open Conflict viewer
async function updateFileFromOverview(basedOnVersion) {
  if (!currentFileDetailsId || !currentFileDetailsData) return;
  const filename = currentFileDetailsData.filename;

  const input = document.createElement('input');
  input.type = 'file';
  input.onchange = async (e) => {
    const file = e.target.files[0];
    if (!file) return;

    // Warn if user picked a file with different name (most likely a mistake)
    if (file.name !== filename) {
      if (!confirm(`You picked "${file.name}" but this file is "${filename}". Continue anyway? It will be uploaded as a new personal file, not an update.`)) {
        return;
      }
    }

    const fd = new FormData();
    fd.append('file', file);
    fd.append('based_on_version', String(basedOnVersion));
    fd.append('file_id', currentFileDetailsId);

    try {
      const res = await fetch('/api/files/upload', {
        method: 'POST',
        headers: { 'Authorization': 'Bearer ' + getToken() },
        body: fd,
      });
      const data = await res.json().catch(() => ({}));

      if (!res.ok) {
        throw new Error(data.error || 'Upload failed');
      }

      if (data.status === 'conflict') {
        showToast('Conflict — someone else updated this file', 'error');
        closeFileDetailsModal();
        if (data.conflict_id && typeof openConflictModal === 'function') {
          openConflictModal(data.conflict_id);
        } else {
          showSection('conflicts');
        }
        return;
      }

      const statusLabels = {
        created: 'Uploaded as new file',
        new_version: `Uploaded as v${data.version}`,
        duplicate: 'Identical content — no upload needed',
        content_exists: 'Content was deduplicated',
      };
      showToast(statusLabels[data.status] || 'Uploaded', 'success');
      // Reload overview to show new version
      openFileDetails(currentFileDetailsId, filename);
      reloadCurrentFilesView();
    } catch (err) {
      showToast(err.message, 'error');
    }
  };
  input.click();
}