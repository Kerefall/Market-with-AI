import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { Catalog } from "@/components/catalog/catalog";

export const metadata: Metadata = { title: "Каталог" };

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
  return <Catalog />;
}
