"use client";

import { useEffect, useState } from "react";
import { api } from "./api";
import { useMarket } from "./market-store";

// Прогноз дополнительный: если он не загрузился, склад работает без него.
export function useStockForecast() {
  const { hasShop, profile, products } = useMarket();
  const [days, setDays] = useState(new Map<string, number | null>());
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    api<{ product_id: number; days_left: number | null }[]>(
      "/seller/stock-forecast",
      { signal: controller.signal },
    )
      .then((items) => {
        if (!controller.signal.aborted)
          setDays(
            new Map(
              items.map((item) => [String(item.product_id), item.days_left]),
            ),
          );
      })
      .catch(() => {});
    return () => controller.abort();
  }, [hasShop, profile.id, products]);
  return days;
}
