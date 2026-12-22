export const pageSize = 20;
const sorts: Record<string, string> = {
  price_asc: "price_asc",
  price_desc: "price_desc",
};

// Адрес списка товаров для страницы каталога. Его строят и сервер, и браузер: так ответ запрашивается один раз.
export function catalogRequest(
  shop: string,
  search: URLSearchParams,
  collectionId = "",
) {
  const page = Number(search.get("page"));
  const offset = Number.isSafeInteger(page) && page > 0 ? (page - 1) * pageSize : 0;
  const request = new URLSearchParams({
    shop_id: shop,
    limit: String(pageSize),
    offset: String(offset),
    in_stock: search.get("stock") === "1" ? "available" : "all",
    sort: sorts[search.get("sort") ?? ""] ?? "new",
  });
  if (collectionId) request.set("collection_id", collectionId);
  for (const [from, to] of [
    ["q", "q"],
    ["category", "category_id"],
    ["min", "min_price"],
    ["max", "max_price"],
  ])
    if (search.get(from) && !(collectionId && from === "category"))
      request.set(to, search.get(from)!);
  return "/catalog/products?" + request;
}

// Первая страница без фильтров: её загружают и общие данные магазина, и сам каталог.
export function firstPage(shop: string) {
  return catalogRequest(shop, new URLSearchParams());
}
