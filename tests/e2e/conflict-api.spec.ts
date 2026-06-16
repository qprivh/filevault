import { test, expect, request } from '@playwright/test';

const BASE_URL = 'https://localhost';

async function createUser(prefix: string) {
  const ctx = await request.newContext({ ignoreHTTPSErrors: true });
  const email = `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2,6)}@test.com`;
  const username = `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2,6)}`;

  const regRes = await ctx.post(`${BASE_URL}/api/v1/auth/register`, {
    data: { username, email, password: 'pass123' }
  });
  const regData = await regRes.json();

  const loginRes = await ctx.post(`${BASE_URL}/api/v1/auth/login`, {
    data: { email, password: 'pass123' }
  });
  const loginData = await loginRes.json();

  return { ctx, userId: regData.user_id, token: loginData.access_token };
}

async function uploadFile(user: any, content: string, name: string, basedOn?: number) {
  const multipart: any = {
    file: { name, mimeType: 'text/plain', buffer: Buffer.from(content) }
  };
  if (basedOn !== undefined) {
    multipart.based_on_version = String(basedOn);
  }
  const res = await user.ctx.post(`${BASE_URL}/api/v1/files/upload`, {
    headers: { Authorization: `Bearer ${user.token}` },
    multipart
  });
  return { status: res.status(), body: await res.json() };
}

test.describe('Conflict API', () => {

  test('upload without based_on creates new version normally', async () => {
    const user = await createUser('normal');
    const filename = `noconflict_${Date.now()}.txt`;

    // v1
    const r1 = await uploadFile(user, 'version 1', filename);
    expect(r1.body.version).toBe(1);

    // v2 без based_on — обычная новая версия
    const r2 = await uploadFile(user, 'version 2', filename);
    expect(r2.body.status).toBe('new_version');
    expect(r2.body.version).toBe(2);
  });

  test('upload based on current version succeeds', async () => {
    const user = await createUser('current');
    const filename = `current_${Date.now()}.txt`;

    const r1 = await uploadFile(user, 'v1', filename);
    expect(r1.body.version).toBe(1);

    // based_on=1 совпадает с current — нет конфликта
    const r2 = await uploadFile(user, 'v2 update', filename, 1);
    expect(r2.body.status).toBe('new_version');
  });

  test('upload based on outdated version creates conflict', async () => {
    const user = await createUser('confli');
    const filename = `conflict_${Date.now()}.txt`;

    // v1
    await uploadFile(user, 'original', filename);

    // v2 (через автоматическую логику — based_on не указан, но новая версия создаётся)
    await uploadFile(user, 'updated', filename);

    // Пытаемся залить v3 на основе v1 (устаревший) → конфликт
    const r3 = await uploadFile(user, 'my parallel edit', filename, 1);
    expect(r3.body.status).toBe('conflict');
    expect(r3.body.conflict_id).toBeTruthy();
  });

  test('list user conflicts', async () => {
    const user = await createUser('lister');
    const filename = `mylist_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    await uploadFile(user, 'my edit', filename, 1); // создаст конфликт

    const res = await user.ctx.get(`${BASE_URL}/api/v1/conflicts`, {
      headers: { Authorization: `Bearer ${user.token}` }
    });
    expect(res.status()).toBe(200);
    const conflicts = await res.json();
    expect(conflicts.length).toBeGreaterThanOrEqual(1);
  });

  test('get conflict details', async () => {
    const user = await createUser('details');
    const filename = `details_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    const conflictRes = await uploadFile(user, 'mine', filename, 1);
    const conflictId = conflictRes.body.conflict_id;

    const res = await user.ctx.get(`${BASE_URL}/api/v1/conflicts/${conflictId}`, {
      headers: { Authorization: `Bearer ${user.token}` }
    });
    expect(res.status()).toBe(200);
    const data = await res.json();
    expect(data.conflict.status).toBe('detected');
    expect(data.content).toBe('mine');
  });

  test('resolve conflict with keep_mine', async () => {
    const user = await createUser('keeper');
    const filename = `keep_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    const conflictRes = await uploadFile(user, 'my version', filename, 1);
    const conflictId = conflictRes.body.conflict_id;

    const resolveRes = await user.ctx.post(`${BASE_URL}/api/v1/conflicts/${conflictId}/resolve`, {
      headers: { Authorization: `Bearer ${user.token}` },
      data: { resolution: 'keep_mine' }
    });
    expect(resolveRes.status()).toBe(200);
    const body = await resolveRes.json();
    expect(body.success).toBe(true);

    // Проверим что статус сменился
    const getRes = await user.ctx.get(`${BASE_URL}/api/v1/conflicts/${conflictId}`, {
      headers: { Authorization: `Bearer ${user.token}` }
    });
    const data = await getRes.json();
    expect(data.conflict.status).toBe('resolved');
    expect(data.conflict.resolution).toBe('keep_mine');
  });

  test('resolve conflict with merged content', async () => {
    const user = await createUser('merger');
    const filename = `merged_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    const conflictRes = await uploadFile(user, 'my edit', filename, 1);
    const conflictId = conflictRes.body.conflict_id;

    const resolveRes = await user.ctx.post(`${BASE_URL}/api/v1/conflicts/${conflictId}/resolve`, {
      headers: { Authorization: `Bearer ${user.token}` },
      data: { resolution: 'merged', merged_content: 'combined content' }
    });
    expect(resolveRes.status()).toBe(200);
  });

  test('merged without content rejected', async () => {
    const user = await createUser('badmerge');
    const filename = `badm_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    const conflictRes = await uploadFile(user, 'mine', filename, 1);
    const conflictId = conflictRes.body.conflict_id;

    const resolveRes = await user.ctx.post(`${BASE_URL}/api/v1/conflicts/${conflictId}/resolve`, {
      headers: { Authorization: `Bearer ${user.token}` },
      data: { resolution: 'merged' } // нет merged_content
    });
    expect(resolveRes.status()).toBe(400);
  });

  test('abandon conflict', async () => {
    const user = await createUser('abandoner');
    const filename = `aban_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    const conflictRes = await uploadFile(user, 'mine', filename, 1);
    const conflictId = conflictRes.body.conflict_id;

    const res = await user.ctx.post(`${BASE_URL}/api/v1/conflicts/${conflictId}/abandon`, {
      headers: { Authorization: `Bearer ${user.token}` }
    });
    expect(res.status()).toBe(200);

    const getRes = await user.ctx.get(`${BASE_URL}/api/v1/conflicts/${conflictId}`, {
      headers: { Authorization: `Bearer ${user.token}` }
    });
    const data = await getRes.json();
    expect(data.conflict.status).toBe('abandoned');
  });

  test('invalid resolution rejected', async () => {
    const user = await createUser('inv');
    const filename = `inv_${Date.now()}.txt`;

    await uploadFile(user, 'v1', filename);
    await uploadFile(user, 'v2', filename);
    const conflictRes = await uploadFile(user, 'mine', filename, 1);
    const conflictId = conflictRes.body.conflict_id;

    const res = await user.ctx.post(`${BASE_URL}/api/v1/conflicts/${conflictId}/resolve`, {
      headers: { Authorization: `Bearer ${user.token}` },
      data: { resolution: 'fight' }
    });
    expect(res.status()).toBe(400);
  });

});