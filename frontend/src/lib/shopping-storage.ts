export type CartEntry = { id: string; quantity: number; selected: boolean };
export type OrderReference = {
  buyer_id?: number;
  number: string;
  email: string;
  shop_id: number;
  created_at: string;
};

function browserStore<T>(key: string, initial: T, parse: (value: unknown) => T) {
  let raw: string | null | undefined;
  let value = initial;
  let persistent = true;
  const event = key + "-change";
  return {
    server: () => initial,
    read() {
      if (!persistent) return value;
      try {
        const next = localStorage.getItem(key);
        if (next !== raw) {
          raw = next;
          value = next ? parse(JSON.parse(next)) : initial;
        }
      } catch {
        // При недоступном хранилище данные остаются в памяти текущего аккаунта.
      }
      return value;
    },
    write(next: T) {
      value = next;
      raw = JSON.stringify(next);
      try {
        localStorage.setItem(key, raw);
      } catch {
        persistent = false;
      }
      window.dispatchEvent(new Event(event));
    },
    subscribe(callback: () => void) {
      const onStorage = (change: StorageEvent) => {
        if (change.key === key || change.key === null) callback();
      };
      window.addEventListener(event, callback);
      window.addEventListener("storage", onStorage);
      return () => {
        window.removeEventListener(event, callback);
        window.removeEventListener("storage", onStorage);
      };
    },
  };
}

function createStores(scope: string) {
  return {
    cart: browserStore<CartEntry[]>("market-cart-v3:" + scope, [], (value) =>
      Array.isArray(value)
        ? value.filter((item): item is CartEntry => Boolean(
            item && typeof item.id === "string" && /^\d+(?::[A-Za-z0-9_-]{1,80})?$/.test(item.id) &&
            Number.isInteger(item.quantity) && item.quantity > 0 && item.quantity <= 1000 && typeof item.selected === "boolean"
          )).slice(0, 50)
        : [],
    ),
    orders: browserStore<OrderReference[]>("market-orders-v3:" + scope, [], (value) =>
      Array.isArray(value)
        ? value.filter((item): item is OrderReference => Boolean(
            item && typeof item.number === "string" && /^ORD-[A-Z0-9-]+$/.test(item.number) &&
            typeof item.email === "string" && typeof item.created_at === "string" && Number.isInteger(item.shop_id) &&
            (item.buyer_id === undefined || (Number.isSafeInteger(item.buyer_id) && item.buyer_id > 0))
          )).slice(0, 100)
        : [],
    ),
  };
}

// При входе товары гостя переходят в корзину аккаунта, а гостевая корзина очищается.
export function adoptGuestCart(userId: number) {
  const guest = shoppingStores().cart;
  const own = shoppingStores(userId).cart;
  const incoming = guest.read();
  if (!incoming.length) return;
  const merged = new Map(own.read().map((item) => [item.id, item]));
  for (const item of incoming) {
    const existing = merged.get(item.id);
    merged.set(item.id, {
      ...item,
      quantity: Math.max(item.quantity, existing?.quantity ?? 0),
    });
  }
  own.write([...merged.values()].slice(0, 50));
  guest.write([]);
}

const stores = new Map<string, ReturnType<typeof createStores>>();
export function shoppingStores(userId?: number) {
  // Общие старые записи не переносим: определить их владельца достоверно невозможно.
  const scope = userId ? "user:" + userId : "guest";
  let current = stores.get(scope);
  if (!current) {
    current = createStores(scope);
    stores.set(scope, current);
  }
  return current;
}
