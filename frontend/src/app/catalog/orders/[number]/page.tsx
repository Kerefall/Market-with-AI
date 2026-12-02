import type { Metadata } from "next";
import { BuyerOrderDetails } from "@/components/catalog/orders";
export const metadata: Metadata = { title: "Заказ покупателя" };
export default async function Page({
  params,
}: {
  params: Promise<{ number: string }>;
}) {
  const { number } = await params;
  return <BuyerOrderDetails number={number} />;
}
