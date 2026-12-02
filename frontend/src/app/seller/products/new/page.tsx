import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { productFormsEnabled } from "@/lib/seller-features";
import { ProductForm } from "@/components/seller/product-form";

export const metadata: Metadata = { title: "Новый товар" };

export default function NewProductPage() {
  if (!productFormsEnabled) redirect("/seller/products");
  return <ProductForm />;
}
