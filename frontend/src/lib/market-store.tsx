"use client";

import { firstPage } from "./catalog-query";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { usePathname, useSearchParams } from "next/navigation";
import { api, dropEarly, ApiError, uploadImage } from "./api";
import { StoreFavicon } from "@/components/store-favicon";
import type { PaymentStatus } from "./order-payment";
import type { SellerOrder, StockMovement } from "./seller-types";

export type Product = {
  id: string;
  shopId?: string;
  name: string;
  category: string;
  description: string;
  details: string;
  variants: string;
  tags: string;
  price: number;
  // Видна только продавцу.
  cost?: number;
  originalPrice?: number;
  stock: number;
  photo: string;
  status: "draft" | "pending" | "published" | "rejected";
  isHidden?: boolean;
  rejectionReason?: string;
  sku?: string;
  brand?: string;
  images?: string[];
  attributes?: { name: string; value: string; group: string }[];
  variantRows?: {
    id: string;
    color: string;
    size: string;
    sku: string;
    price: number;
    stock: number;
  }[];
};

export type StoreProfile = {
  id?: string;
  status?: "pending" | "approved" | "rejected" | "blocked";
  rejectionReason?: string;
  // Правки одобренного магазина, которые ждут проверки, и причина отказа по прошлым правкам.
  changesPending?: boolean;
  changesReason?: string;
  name: string;
  description: string;
  phone?: string;
  email?: string;
  legalForm?: string;
  legalName?: string;
  taxId?: string;
  address?: string;
  bankAccount?: string;
  logo?: string;
  heroImage?: string;
  footerImage?: string;
};

export type User = {
  id: number;
  email: string;
  role: "seller" | "admin" | "buyer";
  display_name: string;
  phone: string;
  is_blocked: boolean;
};
export type Category = { id: number; name: string; parent_id?: number };
// Раздел, а сразу под ним его подкатегории.
export function categoryTree(items: Category[]) {
  return items
    .filter((item) => !items.some((parent) => parent.id === item.parent_id))
    .flatMap((parent) => [
      { ...parent, parent: "" },
      ...items
        .filter((item) => item.parent_id === parent.id)
        .map((item) => ({ ...item, parent: parent.name })),
    ]);
}
export type ApiProduct = {
  id: number;
  category_id: number | null;
  name: string;
  description: string;
  price: number;
  cost?: number;
  original_price?: number;
  stock: number;
  status: Product["status"];
  is_hidden: boolean;
  rejection_reason?: string;
  sku: string;
  brand: string;
  details: string;
  tags: string;
  variants: string;
  variant_rows?: Product["variantRows"];
  images: { url: string }[];
  attributes: { name: string; value: string; group?: string }[];
  shop_id: number;
};
type ApiShop = {
  id: number;
  name: string;
  description: string;
  logo_url: string;
  hero_image_url?: string;
  footer_image_url?: string;
  status: StoreProfile["status"];
  rejection_reason?: string;
  pending_changes?: Partial<
    Pick<
      ApiShop,
      | "name"
      | "description"
      | "logo_url"
      | "hero_image_url"
      | "footer_image_url"
      | "phone"
      | "email"
      | "address"
    >
  >;
  changes_reason?: string;
  phone?: string;
  email?: string;
  legal_form?: string;
  legal_name?: string;
  tax_id?: string;
  address?: string;
  bank_account?: string;
};
type ApiOrder = {
  id: number;
  number: string;
  customer_name: string;
  created_at: string;
  total_amount: number;
  payment_status: PaymentStatus;
  delivery_method?: "courier" | "pickup" | "collection";
  status: SellerOrder["status"];
};
export type Analytics = {
  days?: number;
  funnel?: Record<string, number>;
  from?: string;
  to?: string;
  profit?: number | null;
  profit_missing_units?: number;
  orders_by_status?: Record<string, number>;
  no_sales_products?: { id: number; name: string; category: string }[];

  low_stock_products?: number;
  top_products?: {
    product_id: number;
    name: string;
    sold: number;
    revenue: number;
  }[];
  revenue: number;
  orders_count: number;
  avg_check: number;
  by_day: { date: string; orders: number; revenue: number }[];
};
type MarketState = {
  shops: StoreProfile[];
  user: User | null;
  profile: StoreProfile;
  products: Product[];
  categories: string[];
  categoryOptions: Category[];
  orders: SellerOrder[];
  movements: StockMovement[];
  analytics: Analytics | null;
  hasShop: boolean;
  ready: boolean;
  view: string;
  error: string;
  // Данные на экране есть, но последнее обновление не удалось.
  stale: string;
};
const empty: MarketState = {
  shops: [],
  user: null,
  profile: { name: "", description: "" },
  products: [],
  categories: [],
  categoryOptions: [],
  orders: [],
  movements: [],
  analytics: null,
  hasShop: false,
  ready: false,
  view: "",
  error: "",
  stale: "",
};
type Market = MarketState & {
  refresh: () => void;
  isOwnShop: boolean;
  // Магазин и товары уже можно показывать, даже если ещё неизвестно, кто вошёл.
  storeReady: boolean;
  // Товар, для страницы которого загружены данные.
  view: string;
};
export const MarketContext = createContext<Market>({
  ...empty,
  isOwnShop: false,
  storeReady: false,
  view: "",
  refresh: () => {},
});
const changeEvent = "market-data-change";
function changed() {
  window.dispatchEvent(new Event(changeEvent));
}
export { changed as notifyMarketChange };

export function selectShop(id: string) {
  try {
    localStorage.setItem("market-shop-id", id);
  } catch {}
  changed();
}

async function allPages<T>(path: string, signal?: AbortSignal) {
  const items: T[] = [];
  for (let offset = 0; ; offset += 100) {
    const result = await api<{ items: T[] }>(
      path + (path.includes("?") ? "&" : "?") + "limit=100&offset=" + offset,
      { signal },
    );
    items.push(...result.items);
    if (result.items.length < 100) return items;
  }
}
function profileFromApi(shop: ApiShop): StoreProfile {
  return {
    id: String(shop.id),
    name: shop.name,
    description: shop.description,
    logo: shop.logo_url,
    heroImage: shop.hero_image_url ?? "",
    footerImage: shop.footer_image_url ?? "",
    status: shop.status,
    rejectionReason: shop.rejection_reason ?? "",
    changesPending: Boolean(
      shop.pending_changes && Object.keys(shop.pending_changes).length,
    ),
    changesReason: shop.changes_reason ?? "",
    phone: shop.phone ?? "",
    email: shop.email ?? "",
    legalForm: shop.legal_form ?? "",
    legalName: shop.legal_name ?? "",
    taxId: shop.tax_id ?? "",
    address: shop.address ?? "",
    bankAccount: shop.bank_account ?? "",
  };
}
// Продавец в форме видит и редактирует последнюю сохранённую версию, в том числе ждущую проверки.
function editableProfile(shop: ApiShop) {
  return profileFromApi({ ...shop, ...shop.pending_changes });
}
export function productFromApi(
  product: ApiProduct,
  categories: Category[],
): Product {
  const images = product.images.map((image) => image.url);
  return {
    id: String(product.id),
    shopId: String(product.shop_id),
    name: product.name,
    category:
      categories.find((category) => category.id === product.category_id)
        ?.name ?? "",
    description: product.description,
    price: product.price,
    originalPrice: product.original_price,
    cost: product.cost,
    stock: product.stock,
    status: product.status,
    isHidden: product.is_hidden,
    rejectionReason: product.rejection_reason ?? "",
    photo: images[0] ?? "",
    images,
    sku: product.sku,
    brand: product.brand,
    details: product.details,
    tags: product.tags,
    variants: product.variants,
    attributes: product.attributes.map((attribute) => ({
      ...attribute,
      group: attribute.group || "Обязательные",
    })),
    variantRows: product.variant_rows ?? [],
  };
}

// Состояние витрины из ответов, пришедших вместе со страницей.
export function publicState(
  data: Record<string, unknown>,
  shop: string,
  list: string,
  product: string,
) {
  const all = data["/catalog/categories"] as Category[];
  const visible = data["/catalog/categories?shop_id=" + shop] as Category[];
  const items = (data[list] as { items: ApiProduct[] } | undefined)?.items ?? [];
  const opened = data["/catalog/products/" + product] as ApiProduct | undefined;
  return {
    profile: profileFromApi(data["/catalog/shops/" + shop] as ApiShop),
    hasShop: true,
    categoryOptions: visible,
    categories: visible.map((item) => item.name),
    products: [...items, ...(opened ? [opened] : [])].map((item) =>
      productFromApi(item, all),
    ),
  };
}

export function MarketProvider({
  scope,
  children,
}: {
  scope: "seller" | "catalog";
  children: ReactNode;
}) {
  const pathname = usePathname();
  const requestedShop = useSearchParams().get("shop");
  const [state, setState] = useState<MarketState>(empty);
  const request = useRef<AbortController | null>(null);
  const productPath = pathname.match(/^\/catalog\/(\d+)$/)?.[1] ?? "";
  // Что показано на странице: при сбое прежние данные оставляем, только если это то же самое.
  const view = [scope, requestedShop, productPath].join("|");
  const shown = useRef<string | null>(null);
  const load = useCallback(async () => {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    const signal = controller.signal;
    const next: MarketState = { ...empty, view: productPath };
    let userKnown = false;
    try {
      // Запросы, которые друг от друга не зависят, отправляем сразу все.
      const productId = productPath;
      const publicShop = (id: string) => {
        const shop = encodeURIComponent(id);
        const all = {
          shop: api<ApiShop>("/catalog/shops/" + shop, { signal }),
          products: api<{ items: ApiProduct[] }>(firstPage(shop), { signal }),
          categories: api<Category[]>("/catalog/categories?shop_id=" + shop, { signal }),
        };
        // Ошибку покажет тот, кто дождётся ответа.
        for (const item of Object.values(all)) item.catch(() => {});
        return all;
      };
      const ahead =
        scope === "catalog" && requestedShop ? publicShop(requestedShop) : null;
      const productRequest =
        scope === "catalog" && productId
          ? api<ApiProduct>("/catalog/products/" + productId, { signal })
          : null;
      productRequest?.catch(() => {});
      const shopsRequest =
        scope === "seller" ? api<ApiShop[]>("/shops", { signal }) : null;
      shopsRequest?.catch(() => {});
      const categoriesRequest = api<Category[]>("/catalog/categories", { signal });
      categoriesRequest.catch(() => {});
      const user = await api<User>("/me", { signal }).catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) return null;
        throw error;
      });
      next.user = user;
      userKnown = true;
      if (signal.aborted) return null;
      const categories = await categoriesRequest;
      next.categories = categories.map((category) => category.name);
      next.categoryOptions = categories;
      next.ready = true;
      if (scope === "seller") {
        if (!user || user.role !== "seller") {
          return { state: next, controller };
        }
        const shops = await shopsRequest!;
        next.shops = shops.map(profileFromApi);
        let selected: string | null = null;
        try {
          selected = localStorage.getItem("market-shop-id");
        } catch {}
        if (!shops.some((shop) => String(shop.id) === selected)) {
          selected = shops[0] ? String(shops[0].id) : null;
          try {
            dropEarly();
            if (selected) localStorage.setItem("market-shop-id", selected);
            else localStorage.removeItem("market-shop-id");
          } catch {}
        }
        const lists = Promise.all([
          allPages<ApiProduct>("/seller/products", signal),
          allPages<ApiOrder>("/seller/orders", signal),
          allPages<StockMovement>("/seller/stock-movements", signal),
          api<Analytics>("/seller/analytics?days=7", { signal }),
        ]);
        lists.catch(() => {});
        let shop: ApiShop;
        try {
          shop = await api<ApiShop>("/shop", { signal });
        } catch (error) {
          if (error instanceof ApiError && error.status === 404) {
            return { state: next, controller };
          }
          throw error;
        }
        next.profile = editableProfile(shop);
        next.hasShop = true;
        const [products, orders, movements, analytics] = await lists;
        next.products = products.map((product) =>
          productFromApi(product, categories),
        );
        next.orders = orders.map((order) => ({
          id: String(order.id),
          number: order.number,
          customer: order.customer_name,
          date: order.created_at.slice(0, 10),
          amount: order.total_amount,
          paid: order.payment_status === "paid",
          paymentStatus: order.payment_status,
          deliveryMethod: order.delivery_method,
          shipBy: "",
          delivery: "",
          status: order.status,
        }));
        next.movements = movements.map((movement) => ({
          ...movement,
          id: String(movement.id),
        }));
        next.analytics = analytics;
      } else {
        let shopId = requestedShop;
        const openedProduct = await productRequest;
        if (openedProduct) shopId = String(openedProduct.shop_id);
        let ownedShops: ApiShop[] = [];
        if (user?.role === "seller") {
          ownedShops = await api<ApiShop[]>("/shops", { signal });
          next.shops = ownedShops.map(profileFromApi);
          if (!shopId) {
            let selected: string | null = null;
            try { selected = localStorage.getItem("market-shop-id"); } catch {}
            shopId = String(ownedShops.find((shop) => String(shop.id) === selected)?.id ?? ownedShops[0]?.id ?? "") || null;
          }
        }
        if (!shopId) {
          const first = await api<{ items: ApiProduct[] }>(
            "/catalog/products?limit=1&in_stock=all",
            { signal },
          );
          shopId = first.items[0] ? String(first.items[0].shop_id) : null;
        }
        if (shopId) {
          // Владелец получает карточку своего магазина из авторизованного API, включая ожидание модерации.
          const owned = ownedShops.find((shop) => String(shop.id) === shopId);
          const data = ahead && shopId === requestedShop ? ahead : publicShop(shopId);
          const shop = owned ?? await data.shop.catch(async (error: unknown) => {
            // На витрине вошёл покупатель, а магазин на проверке открыл из кабинета его владелец.
            if (!(error instanceof ApiError) || error.status !== 404) throw error;
            const mine = await api<ApiShop[]>("/shops", { signal, headers: { "x-market-side": "seller" } }).catch(() => []);
            const own = mine.find((shop) => String(shop.id) === shopId);
            if (!own) throw error;
            return own;
          });
          next.profile = profileFromApi(shop);
          next.hasShop = true;
          const [products, visibleCategories] = await Promise.all([
            data.products,
            data.categories,
          ]);
          next.categoryOptions = visibleCategories;
          next.categories = visibleCategories.map((item) => item.name);
          next.products = products.items.map((product) =>
            productFromApi(product, categories),
          );
          if (
            openedProduct &&
            !next.products.some((product) => product.id === productId)
          )
            next.products.push(productFromApi(openedProduct, categories));
        }
      }
      return signal.aborted ? null : { state: next, controller };
    } catch (error) {
      if (signal.aborted) return null;
      const temporary = !(error instanceof ApiError) || error.status >= 500 || error.status === 429;
      return { controller, temporary, userKnown, state: {
        ...next,
        ready: true,
        error: scope === "catalog" && !next.hasShop && error instanceof ApiError && error.status === 404
          ? "" : error instanceof Error ? error.message : "Не удалось загрузить данные.",
      } };
    }
  }, [scope, productPath, requestedShop]);
  const refresh = useCallback(() => {
    void load().then((result) => {
      if (!result || result.controller !== request.current || result.controller.signal.aborted) return;
      if (!("temporary" in result)) {
        shown.current = view;
        setState(result.state);
        return;
      }
      // Временный сбой не должен стирать открытую форму или корзину и «выходить» из аккаунта.
      const same = shown.current === view;
      setState((previous) => {
        if (result.temporary && same)
          return { ...previous, stale: result.state.error };
        return {
          ...result.state,
          user: result.userKnown ? result.state.user : previous.user,
        };
      });
    });
  }, [load, view]);
  useEffect(() => {
    refresh();
    window.addEventListener(changeEvent, refresh);
    const visibleRefresh = () => {
      if (!document.hidden) refresh();
    };
    window.addEventListener("focus", visibleRefresh);
    document.addEventListener("visibilitychange", visibleRefresh);
    const timer =
      scope === "seller"
        ? window.setInterval(visibleRefresh, 30000)
        : undefined;
    return () => {
      request.current?.abort();
      window.removeEventListener(changeEvent, refresh);
      window.removeEventListener("focus", visibleRefresh);
      document.removeEventListener("visibilitychange", visibleRefresh);
      if (timer !== undefined) window.clearInterval(timer);
    };
  }, [refresh, scope]);
  return (
    <MarketContext.Provider
      value={{
        ...state,
        storeReady: state.ready,
        isOwnShop: state.user?.role === "seller"
          && (!requestedShop || requestedShop === state.profile.id)
          && state.shops.some((shop) => shop.id === state.profile.id),
        refresh,
      }}
    >
      <StoreFavicon logo={state.profile.logo} scope={scope} />
      {state.stale && (
        <p role="status" className="market-stale">
          Нет связи с сервером, показаны последние загруженные данные.{" "}
          <button type="button" onClick={refresh}>
            Обновить
          </button>
        </p>
      )}
      {children}
    </MarketContext.Provider>
  );
}
export function useMarket() {
  return useContext(MarketContext);
}

// initial — карточка, какой её открыл продавец: API меняет остаток на разницу и не теряет продажи за время правки.
export async function saveProduct(product: Product, initial?: Product) {
  const categories = await api<Category[]>("/catalog/categories");
  const images = await Promise.all(
    (product.images?.length
      ? product.images
      : product.photo
        ? [product.photo]
        : []
    ).map(uploadImage),
  );
  const data = {
    name: product.name,
    category_id: categories.find(
      (category) => category.name === product.category,
    )?.id,
    description: product.description,
    price: product.price,
    cost: product.cost ?? null,
    stock: product.stock,
    ...(initial ? { stock_was: initial.stock } : {}),
    sku: product.sku ?? "",
    brand: product.brand ?? "",
    details: product.details,
    tags: product.tags,
    variants: product.variants,
    variant_rows: (product.variantRows ?? []).map((row) => ({
      ...row,
      stock_was: initial?.variantRows?.find((old) => old.id === row.id)?.stock,
    })),
    attributes: product.attributes ?? [],
    images,
    ...(product.status === "draft" || product.status === "pending"
      ? { status: product.status }
      : {}),
  };
  const existing = /^\d+$/.test(product.id);
  await api(existing ? "/seller/products/" + product.id : "/seller/products", {
    method: existing ? "PATCH" : "POST",
    body: JSON.stringify(data),
  });
  changed();
}
// Товар из таблицы. Списки обновляются один раз, после всей загрузки.
export async function importProduct(
  row: Pick<Product, "name" | "category" | "price" | "stock" | "description"> & {
    sku: string;
    brand: string;
  },
  categories: Category[],
  status: "draft" | "pending",
) {
  await api("/seller/products", {
    method: "POST",
    body: JSON.stringify({
      name: row.name,
      category_id: categories.find((item) => item.name === row.category)?.id,
      price: row.price,
      stock: row.stock,
      sku: row.sku,
      brand: row.brand,
      description: row.description,
      status,
    }),
  });
}
export async function saveStoreProfile(profile: StoreProfile) {
  const [logo, heroImage, footerImage] = await Promise.all([
    uploadImage(profile.logo ?? ""),
    uploadImage(profile.heroImage ?? ""),
    uploadImage(profile.footerImage ?? ""),
  ]);
  const data = {
    name: profile.name,
    description: profile.description,
    logo_url: logo,
    hero_image_url: heroImage,
    footer_image_url: footerImage,
    phone: profile.phone,
    email: profile.email,
    legal_form: profile.legalForm,
    legal_name: profile.legalName,
    tax_id: profile.taxId,
    address: profile.address,
    bank_account: profile.bankAccount,
  };
  const saved = await api<ApiShop>("/shop", {
    method: profile.id ? "PATCH" : "POST",
    body: JSON.stringify(data),
  });
  changed();
  return editableProfile(saved);
}
export async function deleteProduct(id: string) {
  await api("/seller/products/" + id, { method: "DELETE" });
  changed();
}
export async function toggleProductVisibility(product: Product) {
  if (product.status === "draft" || product.status === "rejected")
    await api("/seller/products/" + product.id, {
      method: "PATCH",
      body: JSON.stringify({ status: "pending" }),
    });
  else if (product.status === "published")
    await api(
      "/seller/products/" + product.id + (product.isHidden ? "/show" : "/hide"),
      { method: "POST" },
    );
  changed();
}
export async function changeOrderStatus(
  id: string,
  status: SellerOrder["status"],
) {
  await api("/seller/orders/" + id + "/status", {
    method: "PATCH",
    body: JSON.stringify({ status }),
  });
  changed();
}
export async function adjustStock(
  id: string,
  quantity: number,
  kind: "receipt" | "writeoff",
  note: string,
  variantId?: string,
) {
  await api("/seller/products/" + id + "/stock-movements", {
    method: "POST",
    body: JSON.stringify({ quantity, kind, note, variant_id: variantId }),
  });
  changed();
}
const priceFormat = new Intl.NumberFormat("ru-RU", {
  style: "currency",
  currency: "RUB",
  maximumFractionDigits: 2,
  minimumFractionDigits: 0,
});
export function formatPrice(price: number) {
  return priceFormat.format(price);
}
export function productSku(product: Product) {
  return product.sku || "−";
}
