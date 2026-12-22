import type { Metadata } from "next";
import { StoreSeedProvider } from "@/components/catalog/store-seed";
import { storeSeed } from "@/lib/store-seed";
import { Catalog } from "@/components/catalog/catalog";

export const metadata: Metadata = { title: "Подборка товаров" };

export default async function CollectionPage({
  params,
  searchParams,
}: PageProps<"/catalog/collections/[id]">) {
  const { id } = await params;
  const seed = await storeSeed(await searchParams, { list: true, collection: id });
  return (
    <StoreSeedProvider seed={seed}>
      <Catalog key={id} collectionId={id} />
    </StoreSeedProvider>
  );
}
