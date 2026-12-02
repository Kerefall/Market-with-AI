import type { Metadata } from "next";
import { OrderList } from "@/components/seller/order-list";

export const metadata: Metadata = { title: "Заказы" };

export default function Page() {
  return <OrderList />;
}
