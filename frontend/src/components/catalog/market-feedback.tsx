"use client";
import { useMarket } from "@/lib/market-store";
import { Button } from "@/components/ui/button";
export function MarketFeedback() {
 const { error, refresh, ready } = useMarket();
 if (!ready) return <p role="status" className="mb-4 text-sm text-muted-foreground">Загрузка магазина...</p>;
 if (!error) return null;
 return <div role="alert" className="mb-5 rounded-lg border bg-white p-4 text-sm"><p>{error}</p><Button variant="outline" onClick={refresh} className="mt-3">Повторить</Button></div>;
}
