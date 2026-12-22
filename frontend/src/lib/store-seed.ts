import { cookies } from "next/headers";
import type { StoreSeed } from "@/components/catalog/store-seed";
import { catalogRequest, firstPage } from "./catalog-query";
import type { ApiProduct } from "./market-store";
import { isPublicCatalog } from "./public-catalog";
import { publicData } from "./seo";

type Search = Record<string, string | string[] | undefined>;

// Данные витрины для первой отрисовки: страница приходит с товарами, а не с пустым местом.
// Если сервер не успел ответить, страница откроется с очертаниями и загрузит данные сама.
export async function storeSeed(
  search: Search,
  options: { product?: string; collection?: string; list?: boolean } = {},
): Promise<StoreSeed | null> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(search))
    if (typeof value === "string") query.set(key, value);
  const read = <T,>(path: string) => publicData<T>(path, 1500);

  const product = options.product
    ? await read<ApiProduct>("/catalog/products/" + options.product)
    : null;
  if (options.product && !product) return null;
  let shop = product ? String(product.shop_id) : (query.get("shop") ?? "");
  if (!shop) {
    // Без номера магазина продавец видит свой, а не первый попавшийся.
    const jar = await cookies();
    if (jar.has("market_session") || jar.has("market_buyer_session")) return null;
    const first = await read<{ items: ApiProduct[] }>(
      "/catalog/products?limit=1&in_stock=all",
    );
    shop = first?.items[0] ? String(first.items[0].shop_id) : "";
  }
  if (!/^\d+$/.test(shop)) return null;

  const listPath = options.list
    ? catalogRequest(shop, query, options.collection)
    : options.product
      ? ""
      : firstPage(shop);
  const listed =
    listPath && isPublicCatalog("catalog/products", new URLSearchParams(listPath.split("?")[1]));
  const paths = [
    "/catalog/shops/" + shop,
    "/catalog/categories",
    "/catalog/categories?shop_id=" + shop,
    ...(listed ? [listPath] : []),
    ...(options.list ? ["/catalog/shops/" + shop + "/collections"] : []),
    ...(!options.list && !options.product ? ["/catalog/shops?limit=100"] : []),
  ];
  const answers = await Promise.all(paths.map((path) => read<unknown>(path)));
  if (answers.slice(0, 3).some((answer) => !answer)) return null;
  const data = Object.fromEntries(
    paths.flatMap((path, index) => (answers[index] ? [[path, answers[index]]] : [])),
  );
  if (product) data["/catalog/products/" + options.product] = product;
  return { shop, product: options.product ?? "", data };
}
