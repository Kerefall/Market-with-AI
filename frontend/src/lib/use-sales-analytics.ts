"use client";

import { useEffect, useState } from "react";
import { api } from "./api";
import { useMarket, type Analytics } from "./market-store";

export function useSalesAnalytics(days: number, sort = "revenue", range: { from: string; to: string } | null = null) {
  const { profile, hasShop, analytics } = useMarket();
  const from = range?.from;
  const to = range?.to;
  const summary = days === 7 && sort === "revenue" && !range;
  const key = JSON.stringify([profile.id, days, sort, from, to]);
  const [result, setResult] = useState<{ key: string; data: Analytics | null; error: string } | null>(null);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    if (!hasShop || summary) return;
    const controller = new AbortController();
    const params = new URLSearchParams({ days: String(days), sort });
    if (from && to) { params.set("from", from); params.set("to", to); }
    void api<Analytics>("/seller/analytics?" + params, { signal: controller.signal })
      .then((data) => {
        if (!controller.signal.aborted) setResult({ key, data, error: "" });
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) setResult({ key, data: null, error: error instanceof Error ? error.message : "Не удалось загрузить статистику." });
      });
    return () => controller.abort();
  }, [hasShop, summary, days, sort, from, to, key, analytics, revision]);
  const current = result?.key === key ? result : null;
  const data = summary ? analytics : current?.data ?? null;
  return {
    data,
    error: summary ? "" : current?.error ?? "",
    loading: hasShop && !data && !current?.error,
    refresh: () => setRevision((value) => value + 1),
  };
}
