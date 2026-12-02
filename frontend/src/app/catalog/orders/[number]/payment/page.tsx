import { redirect } from "next/navigation";

export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ number: string }>;
  searchParams: Promise<{ shop?: string }>;
}) {
  const { number } = await params;
  const { shop } = await searchParams;
  const query = new URLSearchParams({ pay: "1" });
  if (shop) query.set("shop", shop);
  redirect(
    "/catalog/orders/" + encodeURIComponent(number) + "?" + query.toString(),
  );
}
