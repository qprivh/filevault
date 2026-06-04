// ============ TEAMS ============

let currentTeamId = '';

async function loadTeams() {
  const grid = document.getElementById('teams-grid');
  const empty = document.getElementById('teams-empty');
  grid.innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;padding:20px">Loading...</div>';
  try {
    const teams = await apiGet('/api/teams') || [];
    document.getElementById('teams-count').textContent = teams.length ? `(${teams.length})` : '';
    if (teams.length === 0) {
      grid.innerHTML = '';
      empty.style.display = 'block';
      return;
    }
    empty.style.display = 'none';
    grid.innerHTML = teams.map(t => `
      <div class="file-card" onclick="openTeamDetails('${t.id}')">
        <div class="file-icon">👥</div>
        <div class="file-name">${t.name}</div>
        <div class="file-meta">
          <span>${t.description || 'No description'}</span>
        </div>
        <div class="file-actions">
          <button class="btn-sm" onclick="event.stopPropagation(); openTeamDetails('${t.id}')">Manage</button>
        </div>
      </div>
    `).join('');
  } catch(e) {
    grid.innerHTML = '<div style="color:var(--danger);font-family:var(--mono);font-size:13px;padding:20px">Failed to load teams: ' + e.message + '</div>';
  }
}

// ── CREATE TEAM ──
function openCreateTeamModal() {
  document.getElementById('team-modal-title').textContent = 'New Team';
  document.getElementById('team-modal-body').innerHTML = `
    <div class="form-group">
      <label>Team Name</label>
      <input type="text" id="new-team-name" placeholder="Marketing Team" />
    </div>
    <div class="form-group">
      <label>Description</label>
      <input type="text" id="new-team-desc" placeholder="Brief description (optional)" />
    </div>
    <button class="btn-primary" onclick="submitNewTeam()">Create Team →</button>
    <div class="error-msg" id="team-error"></div>
  `;
  document.getElementById('team-modal').classList.add('open');
}

async function submitNewTeam() {
  const name = document.getElementById('new-team-name').value.trim();
  const description = document.getElementById('new-team-desc').value.trim();
  const err = document.getElementById('team-error');
  err.style.display = 'none';

  if (!name) {
    err.textContent = 'Team name is required';
    err.style.display = 'block';
    return;
  }

  try {
    await apiPost('/api/teams', { name, description });
    showToast('Team created!', 'success');
    closeTeamModal();
    loadTeams();
  } catch(e) {
    err.textContent = e.message;
    err.style.display = 'block';
  }
}

// ── TEAM DETAILS ──
async function openTeamDetails(teamId) {
  currentTeamId = teamId;
  document.getElementById('team-modal-title').textContent = 'Team Details';
  document.getElementById('team-modal-body').innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px">Loading...</div>';
  document.getElementById('team-modal').classList.add('open');

  try {
    const team = await apiGet('/api/teams/' + teamId);
    const members = await apiGet('/api/teams/' + teamId + '/members') || [];

    const membersList = members.map(m => `
      <div style="display:flex;align-items:center;justify-content:space-between;padding:10px 14px;background:var(--surface2);border:1px solid var(--border);border-radius:8px;margin-bottom:8px;">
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

    document.getElementById('team-modal-body').innerHTML = `
      <div style="margin-bottom:24px;">
        <div style="font-size:18px;font-weight:700;margin-bottom:4px;">${team.name}</div>
        <div style="font-family:var(--mono);font-size:12px;color:var(--muted);">${team.description || 'No description'}</div>
      </div>

      <div style="font-size:14px;font-weight:700;margin-bottom:12px;color:var(--muted);text-transform:uppercase;letter-spacing:0.5px;">Members (${members.length})</div>
      ${membersList || '<div style="color:var(--muted);font-size:13px;">No members yet</div>'}

      <div style="margin-top:24px;padding-top:20px;border-top:1px solid var(--border);">
        <div style="font-size:14px;font-weight:700;margin-bottom:12px;color:var(--muted);text-transform:uppercase;letter-spacing:0.5px;">Add Member</div>
        <div class="form-group" style="position:relative;">
          <label>Search by email or username</label>
          <input type="text" id="user-search-input" placeholder="alice or alice@..." autocomplete="off"
                 oninput="searchUsers(this.value)" />
          <div id="user-search-results" style="display:none;position:absolute;top:100%;left:0;right:0;background:var(--surface2);border:1px solid var(--border);border-radius:8px;max-height:200px;overflow-y:auto;z-index:10;margin-top:4px;"></div>
          <input type="hidden" id="add-member-id" />
        </div>
        <div class="form-group">
          <label>Role</label>
          <select id="add-member-role" style="width:100%;background:var(--bg);border:1px solid var(--border);color:var(--text);padding:12px 14px;border-radius:8px;font-family:var(--mono);font-size:14px;">
            <option value="viewer">viewer</option>
            <option value="editor">editor</option>
            <option value="admin">admin</option>
          </select>
        </div>
        <button class="btn-primary" onclick="submitAddMember()">Add Member</button>
      </div>
    `;
  } catch(e) {
    document.getElementById('team-modal-body').innerHTML = `<div style="color:var(--danger);">Failed to load: ${e.message}</div>`;
  }
}

async function submitAddMember() {
  const memberId = document.getElementById('add-member-id').value.trim();
  const role     = document.getElementById('add-member-role').value;

  if (!memberId) { showToast('Please select a user from search', 'error'); return; }

  try {
    await apiPost('/api/teams/' + currentTeamId + '/members', {
      member_id: memberId,
      role: role
    });
    showToast('Member added!', 'success');
    openTeamDetails(currentTeamId);
  } catch(e) {
    showToast(e.message, 'error');
  }
}

async function updateMemberRole(memberId, newRole) {
  try {
    await apiPut('/api/teams/' + currentTeamId + '/members/' + memberId + '/role', {
      new_role: newRole
    });
    showToast(`Role updated to ${newRole}`, 'success');
  } catch(e) {
    showToast(e.message, 'error');
  }
}

async function removeMember(memberId) {
  if (!confirm('Remove this member?')) return;
  try {
    await apiDelete('/api/teams/' + currentTeamId + '/members/' + memberId);
    showToast('Member removed', 'success');
    openTeamDetails(currentTeamId);  // reload
  } catch(e) {
    showToast(e.message, 'error');
  }
}

let searchTimer;
async function searchUsers(query) {
  const results = document.getElementById('user-search-results');
  const hiddenInput = document.getElementById('add-member-id');
  hiddenInput.value = '';

  clearTimeout(searchTimer);

  if (!query || query.length < 2) {
    results.style.display = 'none';
    return;
  }

  // Debounce — ждём 250мс после последнего ввода
  searchTimer = setTimeout(async () => {
    try {
      const users = await apiGet('/api/users/search?q=' + encodeURIComponent(query)) || [];
      if (users.length === 0) {
        results.innerHTML = '<div style="padding:10px 14px;color:var(--muted);font-size:13px;">No users found</div>';
      } else {
        results.innerHTML = users.map(u => `
          <div onclick="selectUser('${u.id}', '${u.username}', '${u.email}')"
               style="padding:10px 14px;cursor:pointer;border-bottom:1px solid var(--border);transition:background 0.15s;"
               onmouseover="this.style.background='var(--bg)'"
               onmouseout="this.style.background='transparent'">
            <div style="font-weight:600;font-size:13px;">${u.username}</div>
            <div style="font-family:var(--mono);font-size:11px;color:var(--muted);">${u.email}</div>
          </div>
        `).join('');
      }
      results.style.display = 'block';
    } catch(e) {
      results.innerHTML = '<div style="padding:10px 14px;color:var(--danger);font-size:13px;">Search failed</div>';
      results.style.display = 'block';
    }
  }, 250);
}

function selectUser(id, username, email) {
  document.getElementById('user-search-input').value = `${username} (${email})`;
  document.getElementById('add-member-id').value = id;
  document.getElementById('user-search-results').style.display = 'none';
}