import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { productFormsEnabled } from "@/lib/seller-features";
import { EditProduct } from "@/components/seller/product-form";

export const metadata: Metadata = { title: "Редактирование товара" };

export default async function EditProductPage({
  params,
}: PageProps<"/seller/products/[id]/edit">) {
  if (!productFormsEnabled) redirect("/seller/products");
  const { id } = await params;
  return <EditProduct id={id} />;
}
