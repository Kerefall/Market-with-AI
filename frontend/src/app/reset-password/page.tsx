import { Suspense } from "react";
import { PasswordRecovery } from "@/components/auth/password-recovery";
export const metadata = { title: "Новый пароль · Маркетплейс" };
export default function Page() {
  return (
    <Suspense>
      <PasswordRecovery reset />
    </Suspense>
  );
}
