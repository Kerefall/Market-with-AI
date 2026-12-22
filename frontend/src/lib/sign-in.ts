"use client";

import { useRouter } from "next/navigation";
import { useCallback } from "react";
import { useMarket } from "./market-store";

export function signInLink(shopId?: string) {
  const params = new URLSearchParams();
  if (shopId) params.set("shop", shopId);
  if (typeof window !== "undefined")
    params.set("next", window.location.pathname + window.location.search);
  return "/buyer/login?" + params;
}

// Ведёт гостя на вход и после него возвращает на эту же страницу.
export function useSignIn() {
  const router = useRouter();
  const { profile } = useMarket();
  return useCallback(
    () => router.push(signInLink(profile.id)),
    [router, profile.id],
  );
}
