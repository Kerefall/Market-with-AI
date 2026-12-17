import { Suspense } from "react";
import { PasswordRecovery } from "@/components/auth/password-recovery";
export const metadata = { title: "Восстановление пароля · Маркетплейс" };
export default function Page() {
  return (
    <Suspense>
      <PasswordRecovery />
    </Suspense>
  );
}
