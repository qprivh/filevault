document.addEventListener('DOMContentLoaded', () => {
  // Если есть токен — показываем app
  if (getToken()) {
    userEmail = localStorage.getItem('fv_email') || '';
    showApp();
  }

  // Enter key на формах
  const loginPass = document.getElementById('login-password');
  if (loginPass) loginPass.addEventListener('keydown', e => { if (e.key === 'Enter') login(); });

  const regPass = document.getElementById('reg-password');
  if (regPass) regPass.addEventListener('keydown', e => { if (e.key === 'Enter') register(); });

  // Drag & Drop
  const dropZone = document.getElementById('drop-zone');
  if (dropZone) {
    dropZone.addEventListener('dragover', e => {
      e.preventDefault();
      dropZone.classList.add('dragover');
    });
    dropZone.addEventListener('dragleave', () => dropZone.classList.remove('dragover'));
    dropZone.addEventListener('drop', e => {
      e.preventDefault();
      dropZone.classList.remove('dragover');
      selectedFiles = Array.from(e.dataTransfer.files);
      renderSelectedFiles();
    });
  }
});