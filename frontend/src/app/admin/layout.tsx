import { AdminShell } from "@/components/admin/admin-shell";
import "../seller/seller.css";
import "./admin.css";
export default function Layout({ children }: { children: React.ReactNode }) {
  return <AdminShell>{children}</AdminShell>;
}
