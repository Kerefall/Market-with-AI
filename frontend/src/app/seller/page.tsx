import type { Metadata } from "next";
import { StoreProfileForm } from "@/components/seller/store-profile";

export const metadata: Metadata = { title: "Мои магазины" };

export default function StorePage() {
  return <StoreProfileForm />;
}
