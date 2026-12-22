import { notFound } from "next/navigation";
import { AdminPanel } from "@/components/admin/admin-panel";
export default async function Page({
  params,
}: {
  params: Promise<{ section: string }>;
}) {
  const { section } = await params;
  if (
    ![
      "moderation",
      "complaints",
      "reviews",
      "users",
      "shops",
      "assistant",
    ].includes(section)
  )
    notFound();
  return <AdminPanel key={section} section={section} />;
}
