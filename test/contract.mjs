// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
// Contract test: brown-engine must answer exactly like the POS API.
//   API_URL     the POS API (api), for setup and for the answers to compare with   default http://localhost:3000/api/v1
//   ENGINE_URL  brown-engine                                                         default http://localhost:8080/api/v1
// Needs the POS API with seed data (PP01 in café mode, drink CF-001 Americano). The API key it makes is removed.
const API = process.env.API_URL ?? 'http://localhost:3000/api/v1';
const ENGINE = process.env.ENGINE_URL ?? 'http://localhost:8080/api/v1';
let fails = 0; const ok = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) fails++; };
async function call(base, method, path, { token, key, body } = {}) {
  const r = await fetch(base + path, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token && { Authorization: `Bearer ${token}` }), ...(key && { 'X-API-Key': key }) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = t; }
  return { s: r.status, j, h: r.headers };
}
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const admin = (await call(API, 'POST', '/auth/login', { body: { email: 'admin@pos.local', password: 'Password@123' } })).j.accessToken;
const k = (await call(API, 'POST', '/api-keys', { token: admin, body: { name: 'E2E brown-engine', scopes: ['brown:orders'] } })).j;
const other = (await call(API, 'POST', '/api-keys', { token: admin, body: { name: 'E2E brown-engine other', scopes: ['products:read'] } })).j;
const key = k.key;
const run = Date.now().toString(36).toUpperCase();

// keys
ok((await call(ENGINE, 'GET', '/brown/members/X', {})).s === 401, 'no key: passed on, the POS API says 401');
const bad = await call(ENGINE, 'GET', '/brown/members/X', { key: 'pos_wrong' });
ok(bad.s === 401 && bad.j.message === 'Invalid API key', 'a wrong key: 401 Invalid API key');
const scope = await call(ENGINE, 'GET', '/brown/members/X', { key: other.key });
ok(scope.s === 403 && /brown:orders/.test(scope.j.message), 'a key without brown:orders: 403');
ok((await call(ENGINE, 'GET', '/products', { key })).s === 404, 'anything outside /brown: 404');
ok((await call(ENGINE.replace('/api/v1', ''), 'GET', '/health')).s === 200, 'health: 200');

// members: written through the engine (passed on), read natively, compared with the POS API
const mid = `ENG-${run}`;
const up = await call(ENGINE, 'PUT', `/brown/members/${mid}`, { key, body: { name: 'Engine member', type: 'STAFF' } });
ok(up.s === 200 && up.j.action === 'created', 'PUT member is passed on to the POS API: created');
await call(API, 'POST', `/customers/${up.j.member.id}/points/adjust`, { token: admin, body: { points: 123, reason: 'E2E' } });
const mE = await call(ENGINE, 'GET', `/brown/members/${mid}`, { key });
const mA = await call(API, 'GET', `/brown/members/${mid}`, { key });
ok(mE.s === 200 && mE.j.points === 123, 'engine reads the member: 123 points');
ok(same(mE.j, mA.j), 'member answer is identical to the POS API' + (same(mE.j, mA.j) ? '' : `\n  engine ${JSON.stringify(mE.j)}\n  api    ${JSON.stringify(mA.j)}`));
for (const [p, label] of [[`/brown/members/${mid}-none`, 'unknown member'], ['/brown/members/bad!id', 'bad member id']]) {
  const e = await call(ENGINE, 'GET', p, { key }); const a = await call(API, 'GET', p, { key });
  ok(e.s === a.s && same(e.j, a.j), `${label}: same status (${e.s}) and message`);
}

// quote and order: passed on; status read natively
const items = [{ sku: 'CF-001', quantity: 1, size: 'Large', options: ['50%'] }];
const q = await call(ENGINE, 'POST', '/brown/quote', { key, body: { storeCode: 'PP01', serviceType: 'pickup', items, customer: { memberId: mid } } });
ok(q.s === 200 && q.j.member === true && q.j.total > 0, `quote passed on: total ${q.j.total}, member found`);
const no = q.j.orderNo; // the POS gives the orderNo at checkout
ok(/^BRN-/.test(no ?? ''), `quote passed on with the POS orderNo ${no}`);
const o = await call(ENGINE, 'POST', '/brown/orders', { key, body: { orderNo: no, storeCode: 'PP01', serviceType: 'pickup', total: q.j.total, paymentMethod: 'ABA', items, customer: { memberId: mid } } });
ok(o.s === 200 && o.j.status === 'received', `order passed on: ${o.j.receiptNo}`);
const again = await call(ENGINE, 'POST', '/brown/orders', { key, body: { orderNo: no, storeCode: 'PP01', serviceType: 'pickup', total: q.j.total, paymentMethod: 'ABA', items } });
ok(again.s === 200 && again.j.saleId === o.j.saleId, 'the same order again: the same sale');
const sE = await call(ENGINE, 'GET', `/brown/orders/${no}`, { key }); const sA = await call(API, 'GET', `/brown/orders/${no}`, { key });
ok(sE.s === 200 && same(sE.j, sA.j), 'order status answer is identical to the POS API' + (same(sE.j, sA.j) ? '' : `\n  engine ${JSON.stringify(sE.j)}\n  api    ${JSON.stringify(sA.j)}`));
const c = await call(ENGINE, 'POST', `/brown/orders/${no}/status`, { key, body: { status: 'cancelled', reason: 'E2E' } });
ok(c.s === 200 && c.j.status === 'cancelled', 'cancel passed on');
const sE2 = await call(ENGINE, 'GET', `/brown/orders/${no}`, { key }); const sA2 = await call(API, 'GET', `/brown/orders/${no}`, { key });
ok(sE2.j.status === 'cancelled' && same(sE2.j, sA2.j), 'after cancelling: engine says cancelled, identical to the POS API');
for (const [p, label] of [[`/brown/orders/${no}-none`, 'unknown order'], ['/brown/orders/bad!no', 'bad order number']]) {
  const e = await call(ENGINE, 'GET', p, { key }); const a = await call(API, 'GET', p, { key });
  ok(e.s === a.s && same(e.j, a.j), `${label}: same status (${e.s}) and message`);
}

// a key limited to another store cannot read the order
const stores = (await call(API, 'GET', '/stores', { token: admin })).j;
const otherStore = stores.find((s) => s.code !== 'PP01');
const narrow = (await call(API, 'POST', '/api-keys', { token: admin, body: { name: 'E2E narrow', scopes: ['brown:orders'], storeId: otherStore.id } })).j;
const nE = await call(ENGINE, 'GET', `/brown/orders/${no}`, { key: narrow.key }); const nA = await call(API, 'GET', `/brown/orders/${no}`, { key: narrow.key });
ok(nE.s === 403 && nE.s === nA.s && same(nE.j, nA.j), 'a key for another store: 403, same as the POS API');

// tidy up
await call(API, 'PATCH', `/customers/${up.j.member.id}`, { token: admin, body: { isActive: false, typeId: null } });
for (const x of [k, other, narrow]) if (x?.id) await call(API, 'DELETE', `/api-keys/${x.id}`, { token: admin });
console.log(fails ? `\n${fails} FAILED` : '\nALL PASSED');
process.exit(fails ? 1 : 0);
