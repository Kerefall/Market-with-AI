export const pageSize = 20;

// Первая страница каталога без фильтров: её загружают и общие данные магазина, и сам каталог.
export function firstPage(shop: string) {
  return `/catalog/products?shop_id=${shop}&limit=${pageSize}&offset=0&in_stock=all&sort=new`;
}
