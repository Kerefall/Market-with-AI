import type { Metadata } from "next";
import { Suspense, type ReactNode } from "react";
import { SellerShell } from "@/components/seller/seller-shell";
import { MarketProvider } from "@/lib/market-store";
import "./seller.css";

export const metadata: Metadata = {
  icons: { icon: "/images/brand/market-icon-green.svg" },
  title: {
    default: "Кабинет продавца · Маркетплейс",
    template: "%s · Кабинет продавца",
  },
};

export default function SellerLayout({ children }: { children: ReactNode }) {
  return (
    <Suspense
      fallback={
        <p className="p-8" role="status">
          Загрузка кабинета...
        </p>
      }
    >
      <MarketProvider scope="seller">
        <SellerShell>{children}</SellerShell>
      </MarketProvider>
    </Suspense>
  );
}
