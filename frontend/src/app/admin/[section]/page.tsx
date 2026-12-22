import { notFound } from "next/navigation";
import { AdminJournal } from "@/components/admin/admin-journal";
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
      "journal",
    ].includes(section)
  )
    notFound();
  if (section === "journal") return <AdminJournal />;
  return <AdminPanel key={section} section={section} />;
}
