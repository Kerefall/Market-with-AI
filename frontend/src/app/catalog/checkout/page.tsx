import type { Metadata } from "next";
import { SignedIn } from "@/components/catalog/signed-in";
import { CheckoutForm } from "@/components/catalog/checkout-form";
export const metadata: Metadata = { title: "Оформление заказа" };
export default function Page() {
  return (
    <div className="shop-checkout-page">
      <h1 className="shop-page-title">Оформление</h1>
      <SignedIn title="Войдите, чтобы оформить заказ"><CheckoutForm /></SignedIn>
    </div>
  );
}
