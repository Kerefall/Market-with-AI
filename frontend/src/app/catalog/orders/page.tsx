import type { Metadata } from "next";
import { BuyerOrders } from "@/components/catalog/orders";
export const metadata: Metadata = { title: "Заказы" };
export default function Page() {
  return <BuyerOrders />;
}
