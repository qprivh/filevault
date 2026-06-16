import { test, expect, request } from '@playwright/test';

const BASE_URL = 'https://localhost';

// Helper: создаём пользователя и возвращаем токен + userId
async function createUser(prefix: string) {
  const ctx = await request.newContext({ ignoreHTTPSErrors: true });
  const email = `${prefix}_${Date.now()}@test.com`;
  const username = `${prefix}_${Date.now()}`;

  const regRes = await ctx.post(`${BASE_URL}/api/v1/auth/register`, {
    data: { username, email, password: 'pass123' }
  });
  const regData = await regRes.json();

  const loginRes = await ctx.post(`${BASE_URL}/api/v1/auth/login`, {
    data: { email, password: 'pass123' }
  });
  const loginData = await loginRes.json();

  return {
    ctx,
    userId: regData.user_id,
    token: loginData.access_token,
    email,
    username
  };
}

test.describe('Team API', () => {

  test('create team and get details', async () => {
    const owner = await createUser('owner');

    // Создаём команду
    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Test Team', description: 'API test' }
    });
    expect(createRes.status()).toBe(201);
    const team = await createRes.json();
    expect(team.id).toBeTruthy();
    expect(team.name).toBe('Test Team');

    // Читаем команду
    const getRes = await owner.ctx.get(`${BASE_URL}/api/v1/teams/${team.id}`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    expect(getRes.status()).toBe(200);
    const fetched = await getRes.json();
    expect(fetched.id).toBe(team.id);
    expect(fetched.created_by).toBe(owner.userId);
  });

  test('list user teams', async () => {
    const owner = await createUser('lister');

    // Создаём 3 команды
    for (let i = 1; i <= 3; i++) {
      await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
        headers: { Authorization: `Bearer ${owner.token}` },
        data: { name: `Team ${i}` }
      });
    }

    const res = await owner.ctx.get(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    expect(res.status()).toBe(200);
    const teams = await res.json();
    expect(teams.length).toBeGreaterThanOrEqual(3);
  });

  test('creator is added as admin automatically', async () => {
    const owner = await createUser('admin');
    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Solo team' }
    });
    const team = await createRes.json();

    const membersRes = await owner.ctx.get(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    expect(membersRes.status()).toBe(200);
    const members = await membersRes.json();
    expect(members).toHaveLength(1);
    expect(members[0].role).toBe('admin');
    expect(members[0].user_id).toBe(owner.userId);
  });

  test('admin adds member with role', async () => {
    const owner = await createUser('teamadmin');
    const member = await createUser('newmember');

    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Collab team' }
    });
    const team = await createRes.json();

    const addRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { member_id: member.userId, role: 'editor' }
    });
    expect(addRes.status()).toBe(200);

    // Проверяем что появился
    const membersRes = await owner.ctx.get(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    const members = await membersRes.json();
    expect(members).toHaveLength(2);
    const editor = members.find((m: any) => m.user_id === member.userId);
    expect(editor.role).toBe('editor');
  });

  test('non-admin cannot add members', async () => {
    const owner = await createUser('boss');
    const editor = await createUser('editor');
    const intruder = await createUser('intruder');

    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Guarded team' }
    });
    const team = await createRes.json();

    // Owner добавляет editor
    await owner.ctx.post(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { member_id: editor.userId, role: 'editor' }
    });

    // Editor пытается добавить intruder — должно быть 403
    const addRes = await editor.ctx.post(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${editor.token}` },
      data: { member_id: intruder.userId, role: 'viewer' }
    });
    expect(addRes.status()).toBe(403);
  });

  test('non-member cannot read team', async () => {
    const owner = await createUser('private');
    const outsider = await createUser('outsider');

    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Private team' }
    });
    const team = await createRes.json();

    const getRes = await outsider.ctx.get(`${BASE_URL}/api/v1/teams/${team.id}`, {
      headers: { Authorization: `Bearer ${outsider.token}` }
    });
    expect(getRes.status()).toBe(403);
  });

  test('admin updates member role', async () => {
    const owner = await createUser('promoter');
    const member = await createUser('rookie');

    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Promotion team' }
    });
    const team = await createRes.json();

    await owner.ctx.post(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { member_id: member.userId, role: 'viewer' }
    });

    // Повышаем до editor
    const updRes = await owner.ctx.put(
      `${BASE_URL}/api/v1/teams/${team.id}/members/${member.userId}/role`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { new_role: 'editor' }
    });
    expect(updRes.status()).toBe(200);

    const membersRes = await owner.ctx.get(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    const members = await membersRes.json();
    const updated = members.find((m: any) => m.user_id === member.userId);
    expect(updated.role).toBe('editor');
  });

  test('admin removes member', async () => {
    const owner = await createUser('remover');
    const member = await createUser('tobekick');

    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Kick team' }
    });
    const team = await createRes.json();

    await owner.ctx.post(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { member_id: member.userId, role: 'viewer' }
    });

    const delRes = await owner.ctx.delete(
      `${BASE_URL}/api/v1/teams/${team.id}/members/${member.userId}`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    expect(delRes.status()).toBe(200);

    const membersRes = await owner.ctx.get(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` }
    });
    const members = await membersRes.json();
    expect(members).toHaveLength(1);
  });

  test('invalid role rejected', async () => {
    const owner = await createUser('strict');
    const member = await createUser('weirdo');

    const createRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: 'Strict team' }
    });
    const team = await createRes.json();

    const addRes = await owner.ctx.post(`${BASE_URL}/api/v1/teams/${team.id}/members`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { member_id: member.userId, role: 'superuser' }
    });
    expect(addRes.status()).toBe(400);
  });

  test('empty team name rejected', async () => {
    const owner = await createUser('empty');

    const res = await owner.ctx.post(`${BASE_URL}/api/v1/teams`, {
      headers: { Authorization: `Bearer ${owner.token}` },
      data: { name: '' }
    });
    expect(res.status()).toBe(400);
  });

});