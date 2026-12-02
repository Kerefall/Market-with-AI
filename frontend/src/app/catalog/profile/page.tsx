import type { Metadata } from "next";
import { BuyerProfile } from "@/components/catalog/buyer-profile";

export const metadata: Metadata = { title: "Профиль покупателя" };

export default function Page() {
  return <BuyerProfile />;
}
