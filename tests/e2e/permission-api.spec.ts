import { test, expect, request, APIRequestContext } from '@playwright/test';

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

async function uploadFile(user: any, content: string, name: string) {
  const form = new FormData();
  form.append('file', new Blob([content]), name);
  const res = await user.ctx.post(`${BASE_URL}/api/v1/files/upload`, {
    headers: { Authorization: `Bearer ${user.token}` },
    multipart: { file: { name, mimeType: 'text/plain', buffer: Buffer.from(content) } }
  });
  return res.json();
}

test.describe('Permission API', () => {

  test('owner can check permissions on own file', async () => {
    const owner = await createUser('powner');
    const file = await uploadFile(owner, 'content', `f_${Date.now()}.txt`);

    const res = await owner.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=delete`,
      { headers: { Authorization: `Bearer ${owner.token}` } }
    );
    expect(res.status()).toBe(200);
    const data = await res.json();
    expect(data.allowed).toBe(true);
  });

  test('non-owner gets denied by default', async () => {
    const owner = await createUser('owner');
    const stranger = await createUser('stranger');
    const file = await uploadFile(owner, 'private', `f_${Date.now()}.txt`);

    const res = await stranger.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=read`,
      { headers: { Authorization: `Bearer ${stranger.token}` } }
    );
    expect(res.status()).toBe(200);
    const data = await res.json();
    expect(data.allowed).toBe(false);
  });

  test('owner grants read permission to another user', async () => {
    const owner = await createUser('granter');
    const member = await createUser('reader');
    const file = await uploadFile(owner, 'shared content', `f_${Date.now()}.txt`);

    const grantRes = await owner.ctx.post(`${BASE_URL}/api/v1/permissions`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: {
        user_id: member.userId,
        resource_id: file.file_id,
        resource_type: 'file',
        can_read: true
      }
    });
    expect(grantRes.status()).toBe(201);

    // Reader теперь может читать
    const checkRes = await member.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=read`,
      { headers: { Authorization: `Bearer ${member.token}` } }
    );
    const data = await checkRes.json();
    expect(data.allowed).toBe(true);

    // Но не может писать
    const writeRes = await member.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=write`,
      { headers: { Authorization: `Bearer ${member.token}` } }
    );
    const writeData = await writeRes.json();
    expect(writeData.allowed).toBe(false);
  });

  test('non-owner cannot grant permissions', async () => {
    const owner = await createUser('boss');
    const intruder = await createUser('intruder');
    const victim = await createUser('victim');
    const file = await uploadFile(owner, 'protected', `f_${Date.now()}.txt`);

    const res = await intruder.ctx.post(`${BASE_URL}/api/v1/permissions`, {
      headers: { Authorization: `Bearer ${intruder.token}` },
      data: {
        user_id: victim.userId,
        resource_id: file.file_id,
        resource_type: 'file',
        can_read: true
      }
    });
    expect(res.status()).toBe(403);
  });

  test('list my permissions', async () => {
    const owner = await createUser('giver');
    const recipient = await createUser('recipient');

    // Создаём 2 файла и расшариваем оба
    for (let i = 0; i < 2; i++) {
      const file = await uploadFile(owner, `content ${i}`, `f${i}_${Date.now()}.txt`);
      await owner.ctx.post(`${BASE_URL}/api/v1/permissions`, {
        headers: { Authorization: `Bearer ${owner.token}` },
        data: {
          user_id: recipient.userId,
          resource_id: file.file_id,
          resource_type: 'file',
          can_read: true
        }
      });
    }

    const res = await recipient.ctx.get(`${BASE_URL}/api/v1/permissions/me`, {
      headers: { Authorization: `Bearer ${recipient.token}` }
    });
    expect(res.status()).toBe(200);
    const perms = await res.json();
    expect(perms.length).toBeGreaterThanOrEqual(2);
  });

  test('revoke permission', async () => {
    const owner = await createUser('revoker');
    const member = await createUser('exmember');
    const file = await uploadFile(owner, 'data', `f_${Date.now()}.txt`);

    // Grant
    await owner.ctx.post(`${BASE_URL}/api/v1/permissions`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: {
        user_id: member.userId,
        resource_id: file.file_id,
        resource_type: 'file',
        can_read: true
      }
    });

    // Revoke
    const revokeRes = await owner.ctx.delete(
      `${BASE_URL}/api/v1/permissions?user=${member.userId}&resource=${file.file_id}`,
      { headers: { Authorization: `Bearer ${owner.token}` } }
    );
    expect(revokeRes.status()).toBe(200);

    // Уже нет доступа
    const checkRes = await member.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=read`,
      { headers: { Authorization: `Bearer ${member.token}` } }
    );
    const data = await checkRes.json();
    expect(data.allowed).toBe(false);
  });

  test('update permission to add write access', async () => {
    const owner = await createUser('upgrader');
    const member = await createUser('promoted');
    const file = await uploadFile(owner, 'doc', `f_${Date.now()}.txt`);

    await owner.ctx.post(`${BASE_URL}/api/v1/permissions`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: {
        user_id: member.userId,
        resource_id: file.file_id,
        resource_type: 'file',
        can_read: true
      }
    });

    const updRes = await owner.ctx.put(`${BASE_URL}/api/v1/permissions`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: {
        user_id: member.userId,
        resource_id: file.file_id,
        can_read: true,
        can_write: true
      }
    });
    expect(updRes.status()).toBe(200);

    const checkRes = await member.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=write`,
      { headers: { Authorization: `Bearer ${member.token}` } }
    );
    const data = await checkRes.json();
    expect(data.allowed).toBe(true);
  });

  test('owner lists resource permissions', async () => {
    const owner = await createUser('lister');
    const m1 = await createUser('member1');
    const m2 = await createUser('member2');
    const file = await uploadFile(owner, 'shared', `f_${Date.now()}.txt`);

    for (const m of [m1, m2]) {
      await owner.ctx.post(`${BASE_URL}/api/v1/permissions`, {
        headers: { Authorization: `Bearer ${owner.token}` },
        data: {
          user_id: m.userId,
          resource_id: file.file_id,
          resource_type: 'file',
          can_read: true
        }
      });
    }

    const res = await owner.ctx.get(`${BASE_URL}/api/v1/permissions/resource/${file.file_id}`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    expect(res.status()).toBe(200);
    const perms = await res.json();
    expect(perms.length).toBe(2);
  });

  test('invalid action rejected', async () => {
    const owner = await createUser('strict');
    const file = await uploadFile(owner, 'x', `f_${Date.now()}.txt`);

    const res = await owner.ctx.get(
      `${BASE_URL}/api/v1/permissions/check?resource=${file.file_id}&action=hack`,
      { headers: { Authorization: `Bearer ${owner.token}` } }
    );
    expect(res.status()).toBe(400);
  });

});