import type { Metadata } from "next";
import { Inventory } from "@/components/seller/inventory";

export const metadata: Metadata = { title: "Склад" };

export default function Page() {
  return <Inventory />;
}
