import type { Metadata } from "next";
import { OrderThanks } from "@/components/catalog/order-thanks";

export const metadata: Metadata = { title: "Спасибо за заказ" };

export default function Page() {
  return <OrderThanks />;
}
