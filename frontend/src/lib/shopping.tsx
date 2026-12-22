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
import { adoptGuestCart, shoppingStores, type CartEntry, type OrderReference } from "./shopping-storage";
export type { OrderReference } from "./shopping-storage";
import type { PaymentStatus } from "./order-payment";
import { recordShopEvent } from "./shop-events";
import { useSignIn } from "./sign-in";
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
  payment_status: PaymentStatus;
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
export type CartLine = CartEntry & { product: Product | null };

export function rememberOrder(order: BuyerOrder, userId?: number) {
  const orderStore = shoppingStores(userId).orders;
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

export type Notice = { text: string; added?: boolean };
type ShoppingState = {
  lines: CartLine[];
  count: number;
  references: OrderReference[];
  ready: boolean;
  refreshing: boolean;
  error: string;
  notice: Notice | null;
  dismissNotice: () => void;
  // quiet: карточка товара сама показывает, что товар добавлен.
  add: (product: Product, quantity?: number, variantId?: string, quiet?: boolean) => boolean;
  quantity: (id: string, quantity: number) => void;
  select: (id: string, selected: boolean) => void;
  remove: (id: string) => void;
  removePurchased: (ids: string[]) => void;
  refresh: () => void;
};
const ShoppingContext = createContext<ShoppingState | null>(null);

export function ShoppingProvider({ children }: { children: ReactNode }) {
  const { user, ready } = useMarket();
  const scope = ready ? (user?.id ?? "guest") : "loading";
  return <AccountShoppingProvider key={scope}>{children}</AccountShoppingProvider>;
}
let waiting: [Product, number, string | undefined] | null = null;
function AccountShoppingProvider({ children }: { children: ReactNode }) {
  const { categoryOptions, user, ready: marketReady } = useMarket();
  const userId = user?.id;
  const { cart: cartStore, orders: orderStore } = shoppingStores(userId);
  const cart = useSyncExternalStore(
    cartStore.subscribe,
    marketReady ? cartStore.read : cartStore.server,
    cartStore.server,
  );
  const allReferences = useSyncExternalStore(
    orderStore.subscribe,
    marketReady ? orderStore.read : orderStore.server,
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
  useEffect(() => {
    if (marketReady && userId) adoptGuestCart(userId);
  }, [marketReady, userId]);
  const [products, setProducts] = useState<Record<string, Product | null>>({});
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState<Notice | null>(null);
  const signIn = useSignIn();
  const [revision, setRevision] = useState(0);
  const ids = [...new Set(cart.map((item) => item.id.split(":")[0]))].join(",");
  const refresh = useCallback(() => setRevision((value) => value + 1), []);

  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      if (!marketReady) return;
      if (!ids) { setProducts({}); setRefreshing(false); setError(""); return; }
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
  }, [ids, revision, categoryOptions, marketReady]);
  useEffect(() => {
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [refresh]);

  useEffect(() => {
    if (!marketReady || !userId) return;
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
  }, [userId, revision, marketReady, orderStore]);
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
    // Корзина гостя ждёт входа и до него не показывается.
    lines: userId ? lines : [],
    references,
    ready: hydrated && marketReady,
    refreshing,
    error,
    notice,
    dismissNotice: () => setNotice(null),
    refresh,
    count: userId ? cart.reduce((sum, item) => sum + item.quantity, 0) : 0,
    add(product, amount = 1, variantId, quiet = false) {
      if (!marketReady) {
        // Ещё не знаем, кто вошёл: выполним сразу, как узнаем.
        waiting = [product, amount, variantId];
        return false;
      }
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
        setNotice({ text: "Доступно товара: " + product.stock + " шт." });
        return false;
      }
      if (!existing && current.length >= 50) {
        setNotice({ text: "В корзине может быть не больше 50 разных товаров." });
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
      if (!userId) {
        // После входа товар окажется в корзине аккаунта.
        signIn();
        return false;
      }
      if (product.shopId) recordShopEvent(product.shopId, "cart");
      setNotice(quiet ? null : { text: "Товар добавлен в корзину", added: true });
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
  useEffect(() => {
    if (!waiting || !marketReady) return;
    const [product, amount, variantId] = waiting;
    waiting = null;
    value.add(product, amount, variantId);
  });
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
