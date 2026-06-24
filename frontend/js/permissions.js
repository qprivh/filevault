// ============ PERMISSIONS / SHARING ============

let currentShareFileId = '';
let currentShareFileName = '';

async function openShareModal(fileId, filename) {
  currentShareFileId = fileId;
  currentShareFileName = filename;

  document.getElementById('share-modal-body').innerHTML = '<div style="color:var(--muted);font-family:var(--mono);font-size:13px;">Loading...</div>';
  document.getElementById('share-modal').classList.add('open');

  await renderShareModal();
}

async function renderShareModal() {
  try {
    const perms = await apiGet('/api/v1/permissions/resource/' + currentShareFileId) || [];

    const permsList = perms.length === 0
      ? '<div style="color:var(--muted);font-size:13px;padding:12px 0;">No one else has access yet</div>'
      : perms.map(p => {
          const badges = [];
          if (p.perms.can_read)   badges.push('read');
          if (p.perms.can_write)  badges.push('write');
          if (p.perms.can_delete) badges.push('delete');
          if (p.perms.can_share)  badges.push('share');

          return `
            <div style="display:flex;align-items:center;justify-content:space-between;padding:12px 14px;background:var(--surface2);border:1px solid var(--border);border-radius:8px;margin-bottom:8px;">
              <div>
                <div style="font-weight:600;font-size:13px;font-family:var(--mono);">${p.user_id.substring(0, 12)}...</div>
                <div style="display:flex;gap:6px;margin-top:6px;flex-wrap:wrap;">
                  ${badges.map(b => `<span style="background:rgba(108,99,255,0.15);color:var(--accent);padding:2px 8px;border-radius:4px;font-size:10px;font-family:var(--mono);font-weight:700;">${b}</span>`).join('')}
                </div>
              </div>
              <button class="btn-sm danger" onclick="revokeShare('${p.user_id}')">Revoke</button>
            </div>
          `;
        }).join('');

    document.getElementById('share-modal-body').innerHTML = `
      <div style="margin-bottom:8px;font-family:var(--mono);font-size:12px;color:var(--muted);">${currentShareFileName}</div>

      <div style="font-size:14px;font-weight:700;margin:20px 0 12px;color:var(--muted);text-transform:uppercase;letter-spacing:0.5px;">Currently Shared With (${perms.length})</div>
      ${permsList}

      <div style="margin-top:24px;padding-top:20px;border-top:1px solid var(--border);">
        <div style="font-size:14px;font-weight:700;margin-bottom:12px;color:var(--muted);text-transform:uppercase;letter-spacing:0.5px;">Share With New User</div>

        <div class="form-group" style="position:relative;">
          <label>Search user</label>
          <input type="text" id="share-user-search" placeholder="email or username" autocomplete="off"
                 oninput="searchUsersForShare(this.value)" />
          <div id="share-search-results" style="display:none;position:absolute;top:100%;left:0;right:0;background:var(--surface2);border:1px solid var(--border);border-radius:8px;max-height:200px;overflow-y:auto;z-index:10;margin-top:4px;"></div>
          <input type="hidden" id="share-user-id" />
        </div>

        <div style="display:flex;gap:14px;flex-wrap:wrap;margin-bottom:14px;">
          <label style="display:flex;align-items:center;gap:6px;cursor:pointer;font-size:13px;"><input type="checkbox" id="perm-read" checked /> Read</label>
          <label style="display:flex;align-items:center;gap:6px;cursor:pointer;font-size:13px;"><input type="checkbox" id="perm-write" /> Write</label>
          <label style="display:flex;align-items:center;gap:6px;cursor:pointer;font-size:13px;"><input type="checkbox" id="perm-delete" /> Delete</label>
          <label style="display:flex;align-items:center;gap:6px;cursor:pointer;font-size:13px;"><input type="checkbox" id="perm-share" /> Share</label>
        </div>

        <button class="btn-primary" onclick="submitShare()">Share Access</button>
      </div>
    `;
  } catch(e) {
    document.getElementById('share-modal-body').innerHTML = `<div style="color:var(--danger);">Failed to load: ${e.message}</div>`;
  }
}

let shareSearchTimer;
async function searchUsersForShare(query) {
  const results = document.getElementById('share-search-results');
  document.getElementById('share-user-id').value = '';

  clearTimeout(shareSearchTimer);

  if (!query || query.length < 2) {
    results.style.display = 'none';
    return;
  }

  shareSearchTimer = setTimeout(async () => {
    try {
      const users = await apiGet('/api/v1/users/search?q=' + encodeURIComponent(query)) || [];
      if (users.length === 0) {
        results.innerHTML = '<div style="padding:10px 14px;color:var(--muted);font-size:13px;">No users found</div>';
      } else {
        results.innerHTML = users.map(u => `
          <div onclick="selectUserForShare('${u.id}', '${u.username}', '${u.email}')"
               style="padding:10px 14px;cursor:pointer;border-bottom:1px solid var(--border);"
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

function selectUserForShare(id, username, email) {
  document.getElementById('share-user-search').value = `${username} (${email})`;
  document.getElementById('share-user-id').value = id;
  document.getElementById('share-search-results').style.display = 'none';
}

async function submitShare() {
  const userId = document.getElementById('share-user-id').value;
  if (!userId) { showToast('Please select a user', 'error'); return; }

  const body = {
    user_id: userId,
    resource_id: currentShareFileId,
    resource_type: 'file',
    can_read:   document.getElementById('perm-read').checked,
    can_write:  document.getElementById('perm-write').checked,
    can_delete: document.getElementById('perm-delete').checked,
    can_share:  document.getElementById('perm-share').checked
  };

  try {
    await apiPost('/api/v1/permissions', body);
    showToast('Shared!', 'success');
    renderShareModal();  // reload list
  } catch(e) {
    showToast(e.message, 'error');
  }
}

async function revokeShare(userId) {
  showConfirmModal('Revoke access', 'Revoke access for this user?', async () => {
    try {
      await apiDelete('/api/v1/permissions?user=' + userId + '&resource=' + currentShareFileId);
      showToast('Access revoked', 'success');
      renderShareModal();
    } catch(e) {
      showToast(e.message, 'error');
    }
  });
}

function closeShareModal() {
  document.getElementById('share-modal').classList.remove('open');
}