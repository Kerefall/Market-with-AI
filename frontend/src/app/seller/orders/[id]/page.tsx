import { SellerOrderDetails } from "@/components/seller/order-details";
export const metadata = { title: "Заказ" };
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <SellerOrderDetails id={id} />;
}
