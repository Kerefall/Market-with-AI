import type { Metadata } from "next";
import { Catalog } from "@/components/catalog/catalog";

export const metadata: Metadata = { title: "Подборка товаров" };

export default async function CollectionPage({
  params,
}: PageProps<"/catalog/collections/[id]">) {
  const { id } = await params;
  return <Catalog key={id} collectionId={id} />;
}
