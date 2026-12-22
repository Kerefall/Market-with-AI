import type { MetadataRoute } from "next";
import { publicData, siteUrl } from "@/lib/seo";

export const dynamic = "force-dynamic";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const products: { id: number; shop_id: number }[] = [];
  for (let offset = 0; offset < 5000; offset += 100) {
    const page = await publicData<{ items: { id: number; shop_id: number }[] }>(
      "/catalog/products?in_stock=all&limit=100&offset=" + offset,
    );
    products.push(...(page?.items ?? []));
    if (!page || page.items.length < 100) break;
  }
  const shops = [...new Set(products.map((product) => product.shop_id))];
  return [
    "/catalog/home",
    ...shops.flatMap((id) => ["/catalog/home?shop=" + id, "/catalog?shop=" + id]),
    ...products.map((product) => "/catalog/" + product.id),
  ].map((path) => ({ url: new URL(path, siteUrl).href }));
}
