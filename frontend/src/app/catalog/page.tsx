import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { Catalog } from "@/components/catalog/catalog";
import { StoreSeedProvider } from "@/components/catalog/store-seed";
import { storeSeed } from "@/lib/store-seed";
import { shopMetadata } from "@/lib/seo";

export async function generateMetadata({
  searchParams,
}: PageProps<"/catalog">): Promise<Metadata> {
  return shopMetadata((await searchParams).shop, "/catalog", "Каталог");
}

export default async function CatalogPage({
  searchParams,
}: PageProps<"/catalog">) {
  const search = await searchParams;
  const collection =
    typeof search.collection === "string" ? search.collection : "";
  if (/^[1-9]\d*$/.test(collection)) {
    const next = new URLSearchParams();
    for (const [key, value] of Object.entries(search)) {
      if (
        key !== "collection" &&
        key !== "category" &&
        typeof value === "string"
      )
        next.set(key, value);
    }
    redirect(
      "/catalog/collections/" + collection + (next.size ? "?" + next : ""),
    );
  }
  return (
    <StoreSeedProvider seed={await storeSeed(search, { list: true })}>
      <Catalog />
    </StoreSeedProvider>
  );
}
