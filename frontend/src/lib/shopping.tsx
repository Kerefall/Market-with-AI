"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { recordShopEvent } from "./shop-events";
import { api } from "./api";
import {
  productFromApi,
  useMarket,
  type ApiProduct,
  type Product,
} from "./market-store";

export type DeliveryMethod = "courier" | "pickup" | "collection";
export const deliveryNames: Record<DeliveryMethod, string> = {
  courier: "Курьер",
  pickup: "Пункт выдачи",
  collection: "Самовывоз",
};
export type BuyerOrder = {
  id: number;
  buyer_id?: number;
  discount_amount?: number;
  promo_code?: string;
  shop_id: number;
  number: string;
  customer_name: string;
  customer_email: string;
  customer_phone: string;
  delivery_address: string;
  delivery_method: DeliveryMethod;
  total_amount: number;
  status: "new" | "assembling" | "shipped" | "delivered" | "cancelled";
  payment_status: "unpaid" | "paid" | "failed";
  created_at: string;
  items: {
    variant_id?: string;
    variant_label?: string;
    product_id: number;
    product_name: string;
    quantity: number;
    unit_price: number;
    photo_url: string;
  }[];
  history: { status: BuyerOrder["status"]; changed_at: string }[];
};
export type OrderReference = {
  buyer_id?: number;
  number: string;
  email: string;
  shop_id: number;
  created_at: string;
};
type CartEntry = { id: string; quantity: number; selected: boolean };
export type CartLine = CartEntry & { product: Product | null };

function browserStore<T>(
  key: string,
  initial: T,
  parse: (value: unknown) => T,
) {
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
        /* Корзина остаётся доступна в памяти, если хранилище браузера недоступно. */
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
const cartStore = browserStore<CartEntry[]>("market-cart-v1", [], (value) =>
  Array.isArray(value)
    ? value
        .filter((item): item is CartEntry =>
          Boolean(
            item &&
            typeof item.id === "string" &&
            /^\d+(?::[A-Za-z0-9_-]{1,80})?$/.test(item.id) &&
            Number.isInteger(item.quantity) &&
            item.quantity > 0 &&
            item.quantity <= 1000 &&
            typeof item.selected === "boolean",
          ),
        )
        .slice(0, 50)
    : [],
);
const orderStore = browserStore<OrderReference[]>(
  "market-orders-v1",
  [],
  (value) =>
    Array.isArray(value)
      ? value
          .filter((item): item is OrderReference =>
            Boolean(
              item &&
              typeof item.number === "string" &&
              /^ORD-[A-Z0-9-]+$/.test(item.number) &&
              typeof item.email === "string" &&
              typeof item.created_at === "string" &&
              Number.isInteger(item.shop_id),
            ),
          )
          .slice(0, 50)
      : [],
);

export function rememberOrder(order: BuyerOrder) {
  const reference = {
    buyer_id: order.buyer_id,
    number: order.number,
    email: order.customer_email,
    shop_id: order.shop_id,
    created_at: order.created_at,
  };
  orderStore.write(
    [
      reference,
      ...orderStore.read().filter((item) => item.number !== order.number),
    ].slice(0, 50),
  );
}
export async function trackOrder(
  number: string,
  email: string,
  signal?: AbortSignal,
) {
  const order = await api<BuyerOrder>(
    "/orders/" +
      encodeURIComponent(number) +
      "?email=" +
      encodeURIComponent(email),
    { signal },
  );
  return { ...order, items: order.items ?? [], history: order.history ?? [] };
}

type ShoppingState = {
  lines: CartLine[];
  count: number;
  references: OrderReference[];
  ready: boolean;
  refreshing: boolean;
  error: string;
  notice: string;
  add: (product: Product, quantity?: number, variantId?: string) => boolean;
  quantity: (id: string, quantity: number) => void;
  select: (id: string, selected: boolean) => void;
  remove: (id: string) => void;
  removePurchased: (ids: string[]) => void;
  refresh: () => void;
};
const ShoppingContext = createContext<ShoppingState | null>(null);

export function ShoppingProvider({ children }: { children: ReactNode }) {
  const { categoryOptions, user, ready: marketReady } = useMarket();
  const userId = user?.id;
  const cart = useSyncExternalStore(
    cartStore.subscribe,
    cartStore.read,
    cartStore.server,
  );
  const allReferences = useSyncExternalStore(
    orderStore.subscribe,
    orderStore.read,
    orderStore.server,
  );
  const references = useMemo(
    () =>
      allReferences.filter(
        (item) => !item.buyer_id || item.buyer_id === userId,
      ),
    [allReferences, userId],
  );
  const hydrated = useSyncExternalStore(
    () => () => {},
    () => true,
    () => false,
  );
  const [products, setProducts] = useState<Record<string, Product | null>>({});
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [revision, setRevision] = useState(0);
  const ids = [...new Set(cart.map((item) => item.id.split(":")[0]))].join(",");
  const refresh = useCallback(() => setRevision((value) => value + 1), []);

  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      if (!ids || !categoryOptions.length) return;
      setRefreshing(true);
      setError("");
      try {
        const data = await Promise.all(
          ids.split(",").map(async (id) => {
            try {
              return [
                id,
                productFromApi(
                  await api<ApiProduct>("/catalog/products/" + id, {
                    signal: controller.signal,
                  }),
                  categoryOptions,
                ),
              ] as const;
            } catch (error) {
              if (
                error instanceof Error &&
                "status" in error &&
                error.status === 404
              )
                return [id, null] as const;
              throw error;
            }
          }),
        );
        if (!controller.signal.aborted) setProducts(Object.fromEntries(data));
      } catch (error) {
        if (!controller.signal.aborted)
          setError(
            error instanceof Error
              ? error.message
              : "Не удалось обновить корзину.",
          );
      } finally {
        if (!controller.signal.aborted) setRefreshing(false);
      }
    }
    void load();
    return () => controller.abort();
  }, [ids, revision, categoryOptions]);
  useEffect(() => {
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [refresh]);

  useEffect(() => {
    if (!userId) return;
    const controller = new AbortController();
    api<{ items: BuyerOrder[] }>("/buyer/orders?limit=100", {
      signal: controller.signal,
    })
      .then((result) => {
        if (controller.signal.aborted) return;
        const owned = result.items.map((order) => ({
          buyer_id: userId,
          number: order.number,
          email: order.customer_email,
          shop_id: order.shop_id,
          created_at: order.created_at,
        }));
        const guest = orderStore
          .read()
          .filter(
            (item) => !owned.some((order) => order.number === item.number),
          );
        orderStore.write([...owned, ...guest].slice(0, 100));
      })
      .catch(() => {});
    return () => controller.abort();
  }, [userId, revision]);
  const lines = useMemo(
    () =>
      cart.map((item) => ({
        ...item,
        product: products[item.id.split(":")[0]]
          ? variantProduct(
              products[item.id.split(":")[0]]!,
              item.id.split(":")[1],
            )
          : null,
      })),
    [cart, products],
  );
  function update(id: string, patch: Partial<CartEntry>) {
    cartStore.write(
      cartStore
        .read()
        .map((item) => (item.id === id ? { ...item, ...patch } : item)),
    );
  }
  const value: ShoppingState = {
    lines,
    references,
    ready: hydrated && marketReady,
    refreshing,
    error,
    notice,
    refresh,
    count: cart.length,
    add(product, amount = 1, variantId) {
      const base = product;
      const variant = product.variantRows?.length
        ? (product.variantRows.find((v) => v.id === variantId) ??
          product.variantRows.find((v) => v.stock > 0) ??
          product.variantRows[0])
        : undefined;
      const id = product.id + (variant ? ":" + variant.id : "");
      product = variantProduct(base, variant?.id) ?? product;
      const current = cartStore.read();
      const existing = current.find((item) => item.id === id);
      const quantity = (existing?.quantity ?? 0) + amount;
      if (
        !Number.isInteger(amount) ||
        amount < 1 ||
        quantity > Math.min(product.stock, 1000)
      ) {
        setNotice("Доступно товара: " + product.stock + " шт.");
        return false;
      }
      if (!existing && current.length >= 50) {
        setNotice("В корзине может быть не больше 50 разных товаров.");
        return false;
      }
      setProducts((previous) => ({ ...previous, [base.id]: base }));
      cartStore.write(
        existing
          ? current.map((item) =>
              item.id === id ? { ...item, quantity, selected: true } : item,
            )
          : [...current, { id, quantity, selected: true }],
      );
      if (product.shopId) recordShopEvent(product.shopId, "cart");
      setNotice("Товар добавлен в корзину.");
      return true;
    },
    quantity(id, amount) {
      const stock =
        variantProduct(products[id.split(":")[0]], id.split(":")[1])?.stock ??
        0;
      if (
        Number.isInteger(amount) &&
        amount >= 1 &&
        amount <= Math.min(stock, 1000)
      )
        update(id, { quantity: amount });
    },
    select(id, selected) {
      update(id, { selected });
    },
    remove(id) {
      cartStore.write(cartStore.read().filter((item) => item.id !== id));
    },
    removePurchased(ids) {
      cartStore.write(
        cartStore.read().filter((item) => !ids.includes(item.id)),
      );
    },
  };
  return (
    <ShoppingContext.Provider value={value}>
      {children}
    </ShoppingContext.Provider>
  );
}
export function useShopping() {
  const context = useContext(ShoppingContext);
  if (!context) throw new Error("ShoppingProvider is required");
  return context;
}
export function storeLink(path: string, shopId?: string) {
  return path + (shopId ? "?shop=" + encodeURIComponent(shopId) : "");
}

export function variantProduct(
  product: Product | null | undefined,
  variantId?: string,
): Product | null {
  if (!product) return null;
  if (!product.variantRows?.length) return variantId ? null : product;
  const variant = product.variantRows.find((item) => item.id === variantId);
  return variant
    ? {
        ...product,
        price: variant.price,
        stock: variant.stock,
        sku: variant.sku || product.sku,
        variants: [variant.color, variant.size].filter(Boolean).join(" "),
      }
    : null;
}
