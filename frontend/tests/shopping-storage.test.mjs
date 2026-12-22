import assert from "node:assert/strict";
import { test } from "node:test";
import { adoptGuestCart, shoppingStores } from "../src/lib/shopping-storage.ts";
import { checkoutRequestId, clearCheckoutRequest } from "../src/lib/checkout-request.ts";

const values = new Map();
const storage = {
  getItem: (key) => values.get(key) ?? null,
  setItem: (key, value) => values.set(key, value),
  removeItem: (key) => values.delete(key),
};
globalThis.localStorage = storage;
globalThis.sessionStorage = storage;
globalThis.window = new EventTarget();

const line = { id: "1", quantity: 2, selected: true };
const order = { number: "ORD-FIXTURE", email: "fixture@example.test", shop_id: 1, created_at: "2026-12-10T00:00:00Z" };

test("общие старые записи не присваиваются новому пользователю", () => {
  values.set("market-cart-v1", JSON.stringify([line]));
  values.set("market-orders-v1", JSON.stringify([order]));
  assert.deepEqual(shoppingStores(101).cart.read(), []);
  assert.deepEqual(shoppingStores(101).orders.read(), []);
  assert.deepEqual(shoppingStores().orders.read(), []);
  assert.ok(values.has("market-orders-v1"));
});

test("гость и два аккаунта имеют отдельные корзины и историю", () => {
  const guest = shoppingStores();
  const a = shoppingStores(102);
  const b = shoppingStores(103);
  guest.cart.write([line]);
  guest.orders.write([order]);
  assert.deepEqual(a.cart.read(), []);
  assert.deepEqual(a.orders.read(), []);
  a.cart.write([{ ...line, quantity: 3 }]);
  a.orders.write([{ ...order, buyer_id: 102 }]);
  assert.deepEqual(b.cart.read(), []);
  assert.deepEqual(b.orders.read(), []);
  b.cart.write([{ ...line, id: "2" }]);
  assert.equal(shoppingStores(102).cart.read()[0].quantity, 3);
  assert.equal(guest.cart.read()[0].quantity, 2);
  assert.equal(b.cart.read()[0].id, "2");
});

test("событие изменения корзины касается только её владельца", () => {
  const a = shoppingStores(104);
  const b = shoppingStores(105);
  let aUpdates = 0;
  let bUpdates = 0;
  const stopA = a.cart.subscribe(() => aUpdates++);
  const stopB = b.cart.subscribe(() => bUpdates++);
  a.cart.write([line]);
  assert.equal(aUpdates, 1);
  assert.equal(bUpdates, 0);
  stopA();
  stopB();
});

test("недоступное хранилище не смешивает данные аккаунтов в памяти", () => {
  globalThis.localStorage = { getItem() { throw new Error("Unavailable"); }, setItem() { throw new Error("Unavailable"); } };
  try {
    shoppingStores(106).cart.write([line]);
    assert.deepEqual(shoppingStores(106).cart.read(), [line]);
    assert.deepEqual(shoppingStores(107).cart.read(), []);
  } finally { globalThis.localStorage = storage; }
});

test("повтор оформления стабилен внутри аккаунта и отличается у другого", async () => {
  const payload = JSON.stringify({ items: [line] });
  const guest = await checkoutRequestId(payload);
  const a = await checkoutRequestId(payload, 108);
  const b = await checkoutRequestId(payload, 109);
  assert.notEqual(a, b);
  assert.notEqual(a, guest);
  assert.equal(await checkoutRequestId(payload, 108), a);
  clearCheckoutRequest(108);
  assert.equal(await checkoutRequestId(payload, 109), b);
  assert.notEqual(await checkoutRequestId(payload, 108), a);
});

test("корзина гостя переходит в аккаунт при входе", () => {
  shoppingStores().cart.write([line, { ...line, id: "7", quantity: 1 }]);
  shoppingStores(201).cart.write([{ ...line, quantity: 5 }]);
  adoptGuestCart(201);
  assert.deepEqual(
    shoppingStores(201).cart.read().map(({ id, quantity }) => [id, quantity]),
    [["1", 5], ["7", 1]],
  );
  assert.deepEqual(shoppingStores().cart.read(), []);
});
