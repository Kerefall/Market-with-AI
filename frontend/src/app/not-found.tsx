import type { Metadata } from "next";
import Link from "next/link";
import { PageNotice } from "@/components/page-notice";
import { Button } from "@/components/ui/button";

export const metadata: Metadata = { title: "Страница не найдена" };

export default function NotFound() {
  return (
    <PageNotice
      title="Такой страницы нет"
      text="Возможно, ссылка устарела или в адресе опечатка."
    >
      <Button asChild>
        <Link href="/catalog/home">На главную</Link>
      </Button>
    </PageNotice>
  );
}
