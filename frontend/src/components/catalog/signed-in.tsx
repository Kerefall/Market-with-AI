"use client";

import type { ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { useMarket } from "@/lib/market-store";
import { useSignIn } from "@/lib/sign-in";
import { EmptyState } from "./storefront-ui";

export function SignedIn({ title, children }: { title: string; children: ReactNode }) {
  const { user, ready } = useMarket();
  const signIn = useSignIn();
  if (!ready) return <p role="status" className="shop-loading">Загрузка...</p>;
  if (user) return children;
  return (
    <EmptyState title={title}>
      <Button onClick={signIn}>Войти или зарегистрироваться</Button>
    </EmptyState>
  );
}
