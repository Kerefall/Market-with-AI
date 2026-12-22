"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { SelectField } from "@/components/ui/select";
import { PageHeader, Panel } from "@/components/seller/seller-ui";
import { api } from "@/lib/api";

type Entry = {
  id: number;
  decision: string;
  reason: string;
  created_at: string;
  moderator: string;
  kind: string;
  target_name: string;
};
const kinds: Record<string, string> = {
  product: "Товар",
  shop: "Магазин",
  review: "Отзыв на товар",
  collection: "Подборка",
  user: "Пользователь",
};
const decisions: Record<string, string> = {
  approved: "Одобрено",
  published: "Опубликовано",
  rejected: "Отклонено",
  changes_rejected: "Изменения отклонены",
  blocked: "Заблокировано",
  unblocked: "Разблокировано",
  role_admin: "Роль: администратор",
  role_seller: "Роль: продавец",
  role_buyer: "Роль: покупатель",
};
const pageSize = 50;

export function AdminJournal() {
  const [kind, setKind] = useState("");
  const [items, setItems] = useState<Entry[]>([]);
  const [offset, setOffset] = useState(0);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<Entry[]>(
      `/admin/journal?limit=${pageSize}&offset=${offset}&kind=${kind}`,
      { signal: controller.signal },
    )
      .then((page) => {
        if (controller.signal.aborted) return;
        setItems((current) => (offset ? [...current, ...page] : page));
        setMore(page.length === pageSize);
        setError("");
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [kind, offset]);
  return (
    <>
      <PageHeader
        eyebrow="Управление платформой"
        title="Журнал"
        description="Кто, когда и какое решение принял. Записи нельзя изменить или удалить."
      />
      {error && (
        <p role="alert" className="mb-3 text-destructive">
          {error}
        </p>
      )}
      <Panel
        title="Решения администраторов"
        tools={
          <SelectField
            className="seller-select"
            aria-label="Что показывать"
            value={kind}
            onChange={(event) => {
              setLoading(true);
              setOffset(0);
              setKind(event.target.value);
            }}
          >
            <option value="">Все</option>
            {Object.entries(kinds).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </SelectField>
        }
      >
        <div className="seller-table-scroll">
          <table className="seller-table">
            <thead>
              <tr>
                <th scope="col">Когда</th>
                <th scope="col">Кто</th>
                <th scope="col">Что</th>
                <th scope="col">Решение</th>
                <th scope="col">Причина</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td>
                    {new Date(item.created_at).toLocaleString("ru-RU", {
                      dateStyle: "short",
                      timeStyle: "short",
                    })}
                  </td>
                  <td>{item.moderator || "−"}</td>
                  <td>
                    {item.target_name}
                    <small className="seller-muted block">
                      {kinds[item.kind] ?? item.kind}
                    </small>
                  </td>
                  <td>{decisions[item.decision] ?? item.decision}</td>
                  <td>{item.reason || "−"}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {!items.length && !error && (
            <p className="seller-empty" role="status">
              {loading ? "Загрузка..." : "Решений пока нет."}
            </p>
          )}
        </div>
        {more && (
          <div className="p-4 text-center">
            <Button
              variant="outline"
              onClick={() => setOffset((value) => value + pageSize)}
            >
              Показать ещё
            </Button>
          </div>
        )}
      </Panel>
    </>
  );
}
