import type { Metadata } from "next";
import { StoreHome } from "@/components/catalog/home";
export const metadata: Metadata = { title: "Главная магазина" };
export default function Page() {
  return <StoreHome />;
}
