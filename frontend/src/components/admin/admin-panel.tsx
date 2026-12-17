"use client";
import { SelectField } from "@/components/ui/select";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { DropdownMenu } from "radix-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { formatPrice } from "@/lib/market-store";
import {
  Badge,
  FormDialog,
  PageHeader,
  Panel,
  ProductThumbnail,
  RowMenu,
  SearchInput,
} from "@/components/seller/seller-ui";

type Item = {
  id: number;
  name?: string;
  email?: string;
  display_name?: string;
  role?: string;
  is_blocked?: boolean;
  status?: string;
  created_at?: string;
  shop_name?: string;
  category_name?: string;
  description?: string;
  price?: number;
  stock?: number;
  sku?: string;
  images?: { url: string }[];
  attributes?: { name: string; value: string }[];
  owner_email?: string;
  phone?: string;
  legal_name?: string;
  tax_id?: string;
  address?: string;
  products_count?: number;
  rating?: number;
  body?: string;
  author?: string;
  product_name?: string;
};
const titles: Record<string, string> = {
  moderation: "Модерация",
  reviews: "Отзывы",
  users: "Пользователи",
  shops: "Магазины",
  assistant: "Настройка Люси",
};
const statusNames: Record<string, string> = {
  pending: "На модерации",
  published: "Опубликован",
  approved: "Одобрен",
  rejected: "Отклонён",
  blocked: "Заблокирован",
  draft: "Черновик",
};
function date(value?: string) {
  return value ? new Date(value).toLocaleDateString("ru-RU") : "";
}
async function all<T>(endpoint: string, signal?: AbortSignal) {
  const items: T[] = [];
  for (let offset = 0; ; offset += 100) {
    const page = await api<T[]>(endpoint + "?limit=100&offset=" + offset, {
      signal,
    });
    items.push(...page);
    if (page.length < 100) return items;
  }
}
export function AdminPanel({ section }: { section: string }) {
  const [tab, setTab] = useState("products");
  const [items, setItems] = useState<Item[]>([]);
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [selected, setSelected] = useState<Item | null>(null);
  const [decision, setDecision] = useState("");
  const [notice, setNotice] = useState("");
  const resource =
    section === "moderation"
      ? tab === "products"
        ? "products"
        : "shops"
      : section;
  const load = useCallback(async () => {
    if (section === "assistant") return;
    try {
      const data = await all<Item>("/admin/" + resource);
      setItems(data);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось загрузить данные.");
    } finally {
      setLoading(false);
    }
  }, [resource, section]);
  useEffect(() => {
    const controller = new AbortController();
    if (section !== "assistant")
      all<Item>("/admin/" + resource, controller.signal)
        .then((data) => {
          if (!controller.signal.aborted) setItems(data);
        })
        .catch((e) => {
          if (!controller.signal.aborted) setError(e.message);
        })
        .finally(() => {
          if (!controller.signal.aborted) setLoading(false);
        });
    return () => controller.abort();
  }, [resource, section]);
  async function action(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    try {
      const reason = String(data.get("reason") ?? "").trim();
      if (resource === "users")
        await api("/admin/users/" + selected.id, {
          method: "PATCH",
          body: JSON.stringify({
            role: data.get("role"),
            is_blocked: data.get("blocked") === "on",
          }),
        });
      else if (resource === "reviews")
        await api("/admin/reviews/" + selected.id, {
          method: "PATCH",
          body: JSON.stringify({ status: decision, reason }),
        });
      else if (resource === "shops" && section === "shops")
        await api("/admin/shops/" + selected.id + "/status", {
          method: "PATCH",
          body: JSON.stringify({ status: decision, reason }),
        });
      else
        await api("/admin/" + resource + "/" + selected.id + "/moderate", {
          method: "POST",
          body: JSON.stringify({ decision, reason }),
        });
      setSelected(null);
      setNotice("Изменения сохранены.");
      await load();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось сохранить решение.",
      );
    } finally {
      setPending(false);
    }
  }
  if (section === "assistant") return <AssistantSettings />;
  const visible = items.filter(
    (item) =>
      (!status ||
        (resource === "users"
          ? status === "blocked"
            ? item.is_blocked
            : !item.is_blocked
          : item.status === status)) &&
      [
        item.name,
        item.email,
        item.display_name,
        item.shop_name,
        item.owner_email,
        item.product_name,
        item.author,
        item.body,
      ]
        .join(" ")
        .toLocaleLowerCase("ru-RU")
        .includes(query.trim().toLocaleLowerCase("ru-RU")),
  );
  function open(item: Item, next = "") {
    setSelected(item);
    setDecision(next || item.status || "");
    setError("");
  }
  return (
    <>
      <PageHeader
        eyebrow="Управление платформой"
        title={titles[section] ?? "Модерация"}
      />
      {notice && (
        <p role="status" className="mb-3 text-primary">
          {notice}
        </p>
      )}
      {error && (
        <p role="alert" className="mb-3 text-destructive">
          {error}
        </p>
      )}
      <Panel>
        <div className="admin-toolbar">
          {section === "moderation" ? (
            <div
              className="admin-tabs"
              role="group"
              aria-label="Объекты модерации"
            >
              {[
                ["products", "Карточки товаров"],
                ["shops", "Новые продавцы"],
              ].map(([value, label]) => (
                <button
                  key={value}
                  aria-pressed={tab === value}
                  onClick={() => {
                    setTab(value);
                    setStatus("");
                  }}
                >
                  {label}
                </button>
              ))}
            </div>
          ) : (
            <h2 className="seller-panel-title">{titles[section]}</h2>
          )}
          <div className="seller-toolbar">
            <SearchInput
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <SelectField
              className="seller-select"
              value={status}
              aria-label="Статус"
              onChange={(e) => setStatus(e.target.value)}
            >
              <option value="">Все</option>
              {resource === "users" ? (
                <>
                  <option value="active">Активные</option>
                  <option value="blocked">Заблокированные</option>
                </>
              ) : (
                Object.entries(statusNames)
                  .filter(([key]) =>
                    resource === "products"
                      ? ["pending", "published", "rejected", "draft"].includes(
                          key,
                        )
                      : resource === "reviews"
                        ? ["pending", "published", "rejected"].includes(key)
                        : [
                            "pending",
                            "approved",
                            "rejected",
                            "blocked",
                          ].includes(key),
                  )
                  .map(([key, label]) => (
                    <option value={key} key={key}>
                      {label}
                    </option>
                  ))
              )}
            </SelectField>
          </div>
        </div>
        <div className="seller-table-scroll">
          <table className="seller-table">
            <thead>
              <tr>
                {(resource === "products"
                  ? [
                      "Товар",
                      "Магазин",
                      "Категория",
                      "Дата отправки",
                      "Статус",
                      "",
                    ]
                  : resource === "users"
                    ? [
                        "Пользователь",
                        "Email",
                        "Роль",
                        "Дата регистрации",
                        "Статус",
                        "",
                      ]
                    : resource === "reviews"
                      ? ["Товар", "Автор", "Оценка", "Отзыв", "Статус", ""]
                      : [
                          "Магазин",
                          "Владелец",
                          "Товары",
                          "Дата регистрации",
                          "Статус",
                          "",
                        ]
                ).map((label, i) => (
                  <th key={i} scope="col">
                    {label || <span className="sr-only">Действия</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {visible.map((item) => (
                <tr key={item.id}>
                  {resource === "products" ? (
                    <>
                      <td>
                        <button
                          className="seller-product-cell text-left"
                          onClick={() => open(item)}
                        >
                          <ProductThumbnail
                            photo={item.images?.[0]?.url ?? ""}
                            name=""
                          />
                          {item.name}
                        </button>
                      </td>
                      <td>{item.shop_name}</td>
                      <td>{item.category_name}</td>
                      <td>{date(item.created_at)}</td>
                    </>
                  ) : resource === "users" ? (
                    <>
                      <td>{item.display_name || "Пользователь"}</td>
                      <td>{item.email}</td>
                      <td>
                        {item.role === "buyer"
                          ? "Покупатель"
                          : item.role === "admin"
                            ? "Администратор"
                            : "Продавец"}
                      </td>
                      <td>{date(item.created_at)}</td>
                    </>
                  ) : resource === "reviews" ? (
                    <>
                      <td>{item.product_name}</td>
                      <td>{item.author}</td>
                      <td>{item.rating} / 5</td>
                      <td className="admin-review-text">{item.body}</td>
                    </>
                  ) : (
                    <>
                      <td>
                        <button onClick={() => open(item)}>{item.name}</button>
                      </td>
                      <td>{item.owner_email}</td>
                      <td>{item.products_count}</td>
                      <td>{date(item.created_at)}</td>
                    </>
                  )}
                  <td>
                    <Badge
                      tone={
                        item.is_blocked ||
                        item.status === "rejected" ||
                        item.status === "blocked"
                          ? "gray"
                          : item.status === "pending"
                            ? "orange"
                            : "green"
                      }
                    >
                      {resource === "users"
                        ? item.is_blocked
                          ? "Заблокирован"
                          : "Активен"
                        : (statusNames[item.status ?? ""] ?? item.status)}
                    </Badge>
                  </td>
                  <td>
                    <RowMenu
                      label={
                        "Действия: " + (item.name ?? item.email ?? item.id)
                      }
                    >
                      <DropdownMenu.Item
                        className="seller-menu-item"
                        onSelect={() => open(item)}
                      >
                        {resource === "users"
                          ? "Управление доступом"
                          : "Открыть"}
                      </DropdownMenu.Item>
                      {resource !== "users" && (
                        <>
                          <DropdownMenu.Item
                            className="seller-menu-item"
                            onSelect={() =>
                              open(
                                item,
                                resource === "shops" ? "approved" : "published",
                              )
                            }
                          >
                            Одобрить
                          </DropdownMenu.Item>
                          <DropdownMenu.Item
                            className="seller-menu-item"
                            onSelect={() =>
                              open(
                                item,
                                section === "shops" ? "blocked" : "rejected",
                              )
                            }
                          >
                            {section === "shops"
                              ? "Заблокировать"
                              : "Отклонить"}
                          </DropdownMenu.Item>
                        </>
                      )}
                    </RowMenu>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {loading ? (
            <p className="p-6 seller-muted" role="status">
              Загрузка...
            </p>
          ) : (
            !visible.length && (
              <p className="p-6 seller-muted">Записей пока нет</p>
            )
          )}
        </div>
      </Panel>
      <FormDialog
        open={Boolean(selected)}
        onOpenChange={(value) => {
          if (!pending && !value) setSelected(null);
        }}
        title={
          resource === "products"
            ? "Проверка товара"
            : resource === "shops"
              ? "Проверка магазина"
              : resource === "users"
                ? "Доступ пользователя"
                : "Проверка отзыва"
        }
        description={
          selected?.name ?? selected?.email ?? selected?.product_name ?? ""
        }
      >
        {selected && (
          <form className="admin-detail" onSubmit={action}>
            {resource === "products" && (
              <>
                <div className="admin-product-images">
                  {selected.images?.map((image) => (
                    <ProductThumbnail
                      key={image.url}
                      photo={image.url}
                      name=""
                    />
                  ))}
                </div>
                <p>{selected.description}</p>
                <dl className="admin-detail-list">
                  <div>
                    <dt>Цена</dt>
                    <dd>{formatPrice(selected.price ?? 0)}</dd>
                  </div>
                  <div>
                    <dt>Остаток</dt>
                    <dd>{selected.stock} шт.</dd>
                  </div>
                  <div>
                    <dt>Артикул</dt>
                    <dd>{selected.sku || "Не указан"}</dd>
                  </div>
                  {selected.attributes?.map((attr, i) => (
                    <div key={i}>
                      <dt>{attr.name}</dt>
                      <dd>{attr.value}</dd>
                    </div>
                  ))}
                </dl>
              </>
            )}
            {resource === "shops" && (
              <dl className="admin-detail-list">
                {[
                  ["Владелец", selected.owner_email],
                  ["Телефон", selected.phone],
                  ["Юридическое название", selected.legal_name],
                  ["ИНН", selected.tax_id],
                  ["Адрес", selected.address],
                  ["Описание", selected.description],
                ].map(([label, value]) => (
                  <div key={label}>
                    <dt>{label}</dt>
                    <dd>{value || "Не указано"}</dd>
                  </div>
                ))}
              </dl>
            )}
            {resource === "reviews" && (
              <p>
                {selected.rating} / 5 · {selected.author}
                <br />
                {selected.body}
              </p>
            )}
            {resource === "users" ? (
              <>
                <label className="seller-field">
                  Роль
                  <SelectField
                    className="seller-select"
                    name="role"
                    defaultValue={selected.role}
                  >
                    <option value="buyer">Покупатель</option>
                    <option value="seller">Продавец</option>
                    <option value="admin">Администратор</option>
                  </SelectField>
                </label>
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    name="blocked"
                    defaultChecked={selected.is_blocked}
                  />
                  Заблокировать аккаунт
                </label>
              </>
            ) : (
              <>
                <label className="seller-field">
                  Решение
                  <SelectField
                    value={decision}
                    className="seller-select"
                    required
                    onChange={(e) => setDecision(e.target.value)}
                  >
                    <option value="">Выберите решение</option>
                    <option
                      value={resource === "shops" ? "approved" : "published"}
                    >
                      Одобрить
                    </option>
                    <option
                      value={section === "shops" ? "blocked" : "rejected"}
                    >
                      {section === "shops" ? "Заблокировать" : "Отклонить"}
                    </option>
                  </SelectField>
                </label>
                {["rejected", "blocked"].includes(decision) && (
                  <label className="seller-field">
                    Причина
                    <Textarea name="reason" required maxLength={2000} />
                  </label>
                )}
              </>
            )}
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
            <div className="flex gap-2">
              <Button disabled={pending}>
                {pending ? "Сохранение..." : "Сохранить"}
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={pending}
                onClick={() => setSelected(null)}
              >
                Отмена
              </Button>
            </div>
          </form>
        )}
      </FormDialog>
    </>
  );
}
function AssistantSettings() {
  const [settings, setSettings] = useState<{
    system_prompt: string;
    daily_limit: number;
  } | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [pending, setPending] = useState(false);
  useEffect(() => {
    api<{ system_prompt: string; daily_limit: number }>(
      "/admin/assistant-settings",
    )
      .then(setSettings)
      .catch((e) => setError(e.message));
  }, []);
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!settings) return;
    setPending(true);
    setError("");
    setNotice("");
    try {
      await api("/admin/assistant-settings", {
        method: "PATCH",
        body: JSON.stringify(settings),
      });
      setNotice("Настройки сохранены.");
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось сохранить настройки.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <PageHeader eyebrow="Параметры помощника" title="Настройка Люси" />
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      {settings ? (
        <form onSubmit={save} className="admin-settings">
          <Panel title="Лимит запросов">
            <div className="seller-panel-body">
              <label className="seller-field">
                Системный промпт
                <span className="seller-muted">
                  Инструкции, которые определяют поведение помощника
                </span>
                <Textarea
                  required
                  maxLength={5000}
                  value={settings.system_prompt}
                  onChange={(e) =>
                    setSettings({ ...settings, system_prompt: e.target.value })
                  }
                />
              </label>
            </div>
          </Panel>
          <Panel title="Лимит запросов">
            <div className="seller-panel-body">
              <label className="seller-field">
                Запросов на пользователя в сутки
                <Input
                  type="number"
                  min={1}
                  max={10000}
                  required
                  value={settings.daily_limit}
                  onChange={(e) =>
                    setSettings({
                      ...settings,
                      daily_limit: Number(e.target.value),
                    })
                  }
                />
                <span className="seller-muted">
                  Ограничение количества обращений к помощнику
                </span>
              </label>
            </div>
          </Panel>
          <Button disabled={pending}>
            {pending ? "Сохранение..." : "Сохранить"}
          </Button>
          {notice && (
            <p role="status" className="text-primary">
              {notice}
            </p>
          )}
        </form>
      ) : (
        <p role="status">Загрузка настроек...</p>
      )}
    </>
  );
}
