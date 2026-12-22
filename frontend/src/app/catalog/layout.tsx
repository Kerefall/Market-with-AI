import { Suspense, type ReactNode } from "react";
import {
  CatalogFooter,
  CatalogHeader,
} from "@/components/catalog/catalog-header";
import { MarketProvider } from "@/lib/market-store";
import { earlyRequests } from "@/lib/early-requests";
import { FavoritesProvider } from "@/lib/favorites";
import { ShoppingProvider } from "@/lib/shopping";
import { MarketFeedback } from "@/components/catalog/market-feedback";
import "./catalog.css";

export default function CatalogLayout({ children }: { children: ReactNode }) {
  return (
    <>
    <script dangerouslySetInnerHTML={{ __html: earlyRequests }} />
    <Suspense
      fallback={
        <p className="p-8" role="status">
          Загрузка магазина...
        </p>
      }
    >
      <MarketProvider scope="catalog">
        <ShoppingProvider>
          <FavoritesProvider>
            <div className="catalog-app">
              <CatalogHeader />
              <main className="shop-container">
                <MarketFeedback />
                {children}
              </main>
              <CatalogFooter />
            </div>
          </FavoritesProvider>
        </ShoppingProvider>
      </MarketProvider>
    </Suspense>
    </>
  );
}
