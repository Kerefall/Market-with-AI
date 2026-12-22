import type { Metadata } from "next";
import { ProductDetails } from "@/components/catalog/product-details";
import { pageMetadata, publicData } from "@/lib/seo";

export async function generateMetadata({
  params,
}: PageProps<"/catalog/[id]">): Promise<Metadata> {
  const { id } = await params;
  const product = /^\d+$/.test(id)
    ? await publicData<{
        name: string;
        description: string;
        images: { url: string }[];
      }>("/catalog/products/" + id)
    : null;
  if (!product) return { title: "Страница товара" };
  return pageMetadata(
    product.name,
    product.description || product.name + " на Market.",
    "/catalog/" + id,
    product.images[0]?.url,
  );
}

export default async function CatalogProductPage({ params }: PageProps<"/catalog/[id]">) {
  const { id } = await params;
  return <ProductDetails id={id} />;
}
