"use client";

import { useEffect, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useMarket } from "@/lib/market-store";
import { Button } from "@/components/ui/button";
import { usePathname } from "next/navigation";
import { SellerNavigation } from "./seller-navigation";

export function SellerShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, ready, error, refresh, hasShop } = useMarket();
  useEffect(() => {
    if (ready && !user && !error) router.replace("/login?next=" + encodeURIComponent(pathname));
  }, [ready, user, error, pathname, router]);
  if (error) return <div className="seller-app p-8" role="alert"><p>{error}</p><Button onClick={refresh} className="mt-4">Повторить</Button></div>;
  if (!ready || !user) return <div className="seller-app p-8" role="status">Загрузка кабинета...</div>;
  if (user.role !== "seller") return <div className="seller-app p-8"><p>Кабинет доступен только продавцам.</p><Link href="/login" className="underline">Ко входу</Link></div>;
  const isProductForm =
    pathname === "/seller/products/new" || pathname.endsWith("/edit");
  return (
    <div className="seller-app">
      <a
        href="#main-content"
        className="sr-only bg-white p-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50"
      >
        Перейти к содержимому
      </a>
      {!isProductForm && <SellerNavigation />}
      <main
        id="main-content"
        tabIndex={-1}
        className={isProductForm ? "seller-main-wide" : "seller-main"}
      >
        {!hasShop && pathname !== "/seller" && <p role="status" className="mb-5 rounded-lg border bg-white p-4">Сначала заполните <Link href="/seller" className="text-primary underline">профиль магазина</Link>.</p>}
        {children}
      </main>
    </div>
  );
}
