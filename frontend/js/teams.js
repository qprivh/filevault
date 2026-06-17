let currentTeamId = null;
let currentTeamData = null;

// === Teams list ===

async function loadTeams() {
  try {
    const teams = await apiGet('/api/teams') || [];
    document.getElementById('teams-count').textContent = teams.length ? `(${teams.length})` : '';
    const grid = document.getElementById('teams-grid');
    const empty = document.getElementById('teams-empty');
    if (!teams.length) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }
    empty.style.display = 'none';
    grid.innerHTML = teams.map(t => `
      <div class="file-card" onclick="openTeamView('${t.id}')">
        <div class="file-icon">👥</div>
        <div class="file-name">${t.name}</div>
        <div class="file-meta">
          <span class="file-version">team</span>
        </div>
        <div class="file-actions">
          <button class="btn-sm" onclick="event.stopPropagation(); openTeamView('${t.id}')">Open</button>
        </div>
      </div>
    `).join('');
  } catch (e) {
    showToast('Failed to load teams: ' + e.message, 'error');
  }
}

// === Create team modal (kept for + New Team button) ===

function openCreateTeamModal() {
  document.getElementById('team-modal-title').textContent = 'New Team';
  document.getElementById('team-modal-body').innerHTML = `
    <div class="form-group">
      <label>Team Name</label>
      <input type="text" id="new-team-name" placeholder="Marketing Team" />
    </div>
    <div class="form-group">
      <label>Description (optional)</label>
      <input type="text" id="new-team-desc" placeholder="What is this team for..." />
    </div>
    <button class="btn-primary" onclick="submitNewTeam()">Create Team</button>
  `;
  document.getElementById('team-modal').classList.add('open');
}

function closeTeamModal() {
  document.getElementById('team-modal').classList.remove('open');
}

async function submitNewTeam() {
  const name = document.getElementById('new-team-name').value.trim();
  const desc = document.getElementById('new-team-desc').value.trim();
  if (!name) { showToast('Team name required', 'error'); return; }
  try {
    await apiPost('/api/teams', { name, description: desc });
    showToast('Team created!', 'success');
    closeTeamModal();
    loadTeams();
  } catch (e) {
    showToast(e.message, 'error');
  }
}

// === Team View (full-screen section) ===

async function openTeamView(teamId) {
  currentTeamId = teamId;
  currentTeamRole = null;
  showSection('team-view');

  document.getElementById('team-view-name').textContent = 'Loading...';
  document.getElementById('team-view-desc').textContent = '';

  try {
    const team = await apiGet('/api/teams/' + teamId);
    currentTeamData = team;
    document.getElementById('team-view-name').textContent = team.name;
    document.getElementById('team-view-desc').textContent = team.description || 'No description';

    // Determine current user's role in the team
    const members = await apiGet('/api/teams/' + teamId + '/members') || [];
    const myId = getCurrentUserId();
    const me = members.find(m => m.user_id === myId);
    console.log('TEAM VIEW DEBUG:', { myId, membersCount: members.length, members, me });
    currentTeamRole = me ? me.role : null;
    console.log('TEAM VIEW SET ROLE:', currentTeamRole);
    currentTeamRole = me ? me.role : null;

    switchTeamTab('files');
  } catch (e) {
    document.getElementById('team-view-name').textContent = 'Failed to load';
    document.getElementById('team-view-desc').textContent = e.message;
  }
}

function switchTeamTab(tab) {
  document.getElementById('team-tab-files').classList.toggle('active', tab === 'files');
  document.getElementById('team-tab-settings').classList.toggle('active', tab === 'settings');
  document.getElementById('team-view-files').style.display    = tab === 'files'    ? '' : 'none';
  document.getElementById('team-view-settings').style.display = tab === 'settings' ? '' : 'none';

  if (tab === 'files')    loadTeamFiles(currentTeamId);
  if (tab === 'settings') loadTeamSettings(currentTeamId);
}

async function loadTeamFiles(teamId) {
  const grid = document.getElementById('team-files-grid');
  const empty = document.getElementById('team-files-empty');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px;">Loading...</div>';
  empty.style.display = 'none';
  try {
    const resp = await apiGet('/api/files/?team_id=' + teamId);
    const files = (resp && resp.files) || [];
    if (!files.length) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }

    const canWrite  = currentTeamRole === 'admin' || currentTeamRole === 'editor';
    const canDelete = currentTeamRole === 'admin';
    const canShare  = currentTeamRole === 'admin';

    grid.innerHTML = files.map(f => {
     const historyBtn  = `<button class="btn-icon" data-tooltip="History" onclick="showHistory('${f.file_id}','${f.filename}')">🕒</button>`;
      const downloadBtn = `<button class="btn-icon" data-tooltip="Download" onclick="downloadFile('${f.file_id}','${f.filename}')">⬇️</button>`;
      const shareBtn    = canShare  ? `<button class="btn-icon" data-tooltip="Share" onclick="openShareModal('${f.file_id}','${f.filename}')">🔗</button>` : '';
      const deleteBtn   = canDelete ? `<button class="btn-icon danger" data-tooltip="Delete" onclick="deleteFile('${f.file_id}','${f.filename}')">🗑️</button>` : '';
      return `
       <div class="file-card" onclick="openFileDetails('${f.file_id}','${f.filename}')" style="cursor:pointer;">
          <div class="file-icon">${getFileIcon(f.filename)}</div>
          <div class="file-name">${f.filename}</div>
          <div class="file-meta">
            <span class="file-version">v${f.version}</span>
            <span>${formatSize(f.size)}</span>
          </div>
          <div class="file-actions">
            ${historyBtn}
            ${downloadBtn}
            ${shareBtn}
            ${deleteBtn}
          </div>
        </div>
      `;
    }).join('');
  } catch (e) {
    grid.innerHTML = `<div style="color:var(--danger);padding:20px;">${e.message}</div>`;
  }
}

async function loadTeamSettings(teamId) {
  const list = document.getElementById('team-members-list');
  list.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;">Loading...</div>';
  try {
    const members = await apiGet('/api/teams/' + teamId + '/members') || [];
    document.getElementById('team-members-count').textContent = members.length ? `(${members.length})` : '';
    if (!members.length) {
      list.innerHTML = '<div style="color:var(--muted);font-size:13px;">No members yet</div>';
      return;
    }
    list.innerHTML = members.map(m => `
      <div class="member-row">
        <div>
          <div style="font-weight:600;font-size:14px;">${m.username || m.user_id.substring(0, 8)}</div>
          <div style="font-family:var(--mono);font-size:11px;color:var(--muted);">${m.email || ''}</div>
        </div>
        <div style="display:flex;gap:8px;align-items:center;">
          <select onchange="updateMemberRole('${m.user_id}', this.value)" style="background:var(--bg);border:1px solid var(--border);color:var(--text);padding:6px 10px;border-radius:6px;font-family:var(--mono);font-size:12px;">
            <option value="admin"  ${m.role === 'admin'  ? 'selected' : ''}>admin</option>
            <option value="editor" ${m.role === 'editor' ? 'selected' : ''}>editor</option>
            <option value="viewer" ${m.role === 'viewer' ? 'selected' : ''}>viewer</option>
          </select>
          <button class="btn-sm danger" onclick="removeMember('${m.user_id}')">Remove</button>
        </div>
      </div>
    `).join('');
  } catch (e) {
    list.innerHTML = `<div style="color:var(--danger);">Failed to load: ${e.message}</div>`;
  }
}

// === Members management ===

async function submitAddMember() {
  const memberId = document.getElementById('add-member-id').value.trim();
  const role     = document.getElementById('add-member-role').value;
  if (!memberId) { showToast('Please select a user from search', 'error'); return; }
  try {
    await apiPost('/api/teams/' + currentTeamId + '/members', { member_id: memberId, role });
    showToast('Member added!', 'success');
    document.getElementById('add-member-id').value = '';
    document.getElementById('user-search-input').value = '';
    loadTeamSettings(currentTeamId);
  } catch (e) {
    showToast(e.message, 'error');
  }
}

async function updateMemberRole(memberId, newRole) {
  try {
    await apiPut(`/api/teams/${currentTeamId}/members/${memberId}/role`, { new_role: newRole });
    showToast('Role updated', 'success');
    loadTeamSettings(currentTeamId);
  } catch (e) {
    showToast(e.message, 'error');
  }
}

async function removeMember(memberId) {
  if (!confirm('Remove this member?')) return;
  try {
    await apiDelete(`/api/teams/${currentTeamId}/members/${memberId}`);
    showToast('Member removed', 'success');
    loadTeamSettings(currentTeamId);
  } catch (e) {
    showToast(e.message, 'error');
  }
}

// === Upload to team ===

async function uploadToCurrentTeam() {
  if (!currentTeamId) return;
  const input = document.createElement('input');
  input.type = 'file';
  input.onchange = async (e) => {
    const file = e.target.files[0];
    if (!file) return;
    const fd = new FormData();
    fd.append('file', file);
    fd.append('team_id', currentTeamId);
    try {
      const res = await fetch('/api/files/upload', {
        method: 'POST',
        headers: { 'Authorization': 'Bearer ' + getToken() },
        body: fd,
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.error || 'Upload failed');
      }
      showToast('File uploaded to team!', 'success');
      loadTeamFiles(currentTeamId);
    } catch (err) {
      showToast(err.message, 'error');
    }
  };
  input.click();
}

// === User search for adding members ===

let searchTimeout = null;
async function searchUsers(query) {
  clearTimeout(searchTimeout);
  const results = document.getElementById('user-search-results');
  if (!query || query.length < 2) {
    results.style.display = 'none';
    return;
  }
  searchTimeout = setTimeout(async () => {
    try {
      const users = await apiGet('/api/users/search?q=' + encodeURIComponent(query)) || [];
      if (!users.length) {
        results.innerHTML = '<div style="padding:10px;color:var(--muted);font-size:13px;">No users found</div>';
        results.style.display = 'block';
        return;
      }
      results.innerHTML = users.map(u => `
        <div style="padding:10px 14px;cursor:pointer;border-bottom:1px solid var(--border);"
             onmouseover="this.style.background='var(--surface)'"
             onmouseout="this.style.background=''"
             onclick="selectUserForAdd('${u.id}', '${u.username}', '${u.email}')">
          <div style="font-weight:600;font-size:13px;">${u.username}</div>
          <div style="font-family:var(--mono);font-size:11px;color:var(--muted);">${u.email}</div>
        </div>
      `).join('');
      results.style.display = 'block';
    } catch (e) {
      results.innerHTML = `<div style="padding:10px;color:var(--danger);">${e.message}</div>`;
      results.style.display = 'block';
    }
  }, 200);
}

function selectUserForAdd(userId, username, email) {
  document.getElementById('user-search-input').value = `${username} <${email}>`;
  document.getElementById('add-member-id').value = userId;
  document.getElementById('user-search-results').style.display = 'none';
}