"use client";
import { PageNotice } from "@/components/page-notice";
import { Button } from "@/components/ui/button";

export default function ErrorPage({ retry }: { retry: () => void }) {
  return (
    <PageNotice
      title="Что-то пошло не так"
      text="Попробуйте открыть страницу ещё раз. Корзина и данные аккаунта сохранены."
    >
      <Button onClick={() => retry()}>Попробовать снова</Button>
    </PageNotice>
  );
}
