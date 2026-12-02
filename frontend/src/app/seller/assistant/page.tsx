import type { Metadata } from "next";
import { AssistantChat } from "@/components/seller/assistant-chat";

export const metadata: Metadata = { title: "ИИ-помощник Люся" };

export default function Page() {
  return <AssistantChat />;
}
