import { Suspense } from "react";
import type { Metadata } from "next";
import { AuthForm } from "@/components/auth/auth-form";
export const metadata: Metadata = { title: "Вход покупателя" };
export default function Page() {
  return (
    <Suspense>
      <AuthForm mode="login" audience="buyer" />
    </Suspense>
  );
}
