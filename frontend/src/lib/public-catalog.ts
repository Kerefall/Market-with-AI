// Ответы витрины, одинаковые для всех посетителей: их можно ненадолго запоминать.
// Поиск по словам и фильтр по цене не запоминаем: вариантов слишком много.
const paths =
  /^catalog\/(?:categories|products(?:\/\d+(?:\/related)?)?|shops(?:\/\d+(?:\/collections)?)?)$/;
const params = new Set([
  "shop_id",
  "category_id",
  "collection_id",
  "sort",
  "in_stock",
  "limit",
  "offset",
]);

export function isPublicCatalog(endpoint: string, search: URLSearchParams) {
  return paths.test(endpoint) && [...search.keys()].every((key) => params.has(key));
}

// Действия, после которых витрина не меняется.
export function changesCatalog(endpoint: string) {
  return !/^(?:auth|ai|buyer|complaints|uploads|me|seller\/notifications|catalog\/(?:events|assistant))(?:\/|$)/.test(
    endpoint,
  );
}

export const catalogTag = "catalog";
