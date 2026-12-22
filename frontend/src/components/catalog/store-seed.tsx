"use client";

import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import { rememberPublic } from "@/lib/api";
import { firstPage } from "@/lib/catalog-query";
import { MarketContext, publicState, useMarket } from "@/lib/market-store";

export type StoreSeed = {
  shop: string;
  product: string;
  // Адрес запроса и ответ на него.
  data: Record<string, unknown>;
};

const SeedContext = createContext<StoreSeed["data"]>({});

// Ответ, пришедший вместе со страницей. Дальше компонент обновляет его обычным запросом.
export function useSeeded<T>(path: string): T | undefined {
  return useContext(SeedContext)[path] as T | undefined;
}

export function StoreSeedProvider({
  seed,
  children,
}: {
  seed: StoreSeed | null;
  children: ReactNode;
}) {
  const market = useMarket();
  // При первом открытии те же данные не запрашиваем повторно.
  useState(() => {
    if (typeof window !== "undefined" && seed && !market.ready) rememberPublic(seed.data);
  });
  const seeded = useMemo(
    () =>
      seed
        ? publicState(seed.data, seed.shop, firstPage(seed.shop), seed.product)
        : null,
    [seed],
  );
  const value = useMemo(() => {
    if (!seed || !seeded) return market;
    const loaded = market.ready && market.hasShop && market.profile.id === seed.shop;
    if (!loaded) {
      // Магазин точно недоступен: показываем это, а не сохранённую страницу.
      if (market.ready && !market.hasShop && !market.error) return market;
      return { ...market, ...seeded, storeReady: true, isOwnShop: false };
    }
    const missing = seeded.products.filter(
      (item) =>
        item.id === seed.product &&
        !market.products.some((product) => product.id === item.id),
    );
    return missing.length && market.view !== seed.product
      ? { ...market, products: [...market.products, ...missing] }
      : market;
  }, [market, seed, seeded]);
  return (
    <SeedContext.Provider value={seed?.data ?? {}}>
      <MarketContext.Provider value={value}>{children}</MarketContext.Provider>
    </SeedContext.Provider>
  );
}
