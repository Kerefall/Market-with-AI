import type { Metadata } from "next";
import { Cart } from "@/components/catalog/cart";
export const metadata: Metadata = { title: "Корзина" };
export default function Page() {
  return <Cart />;
}
