import type { Metadata } from "next";
import { SignedIn } from "@/components/catalog/signed-in";
import { Cart } from "@/components/catalog/cart";
export const metadata: Metadata = { title: "Корзина" };
export default function Page() {
  return <SignedIn title="Войдите, чтобы пользоваться корзиной"><Cart /></SignedIn>;
}
