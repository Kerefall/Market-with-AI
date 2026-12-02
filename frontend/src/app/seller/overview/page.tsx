import type { Metadata } from "next";
import { Overview } from "@/components/seller/overview";

export const metadata: Metadata = { title: "Обзор" };

export default function Page() {
  return <Overview />;
}
