"use client";
import { SelectField } from "@/components/ui/select";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { DropdownMenu } from "radix-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { api, ApiError } from "@/lib/api";
import { complaintReasons } from "@/lib/complaints";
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
  details?: string;
  brand?: string;
  tags?: string;
  variants?: string;
  variant_rows?: {
    id: string;
    color: string;
    size: string;
    price: number;
    stock: number;
  }[];
  // Версия содержимого, которую видит администратор: решение по устаревшей версии API отклонит.
  content_version?: number;
  pending_changes?: Record<string, string> | null;
  last_decision?: { decision: string; reason: string; created_at: string } | null;
  reason?: string;
  owner_blocked?: boolean;
  logo_url?: string;
  hero_image_url?: string;
  footer_image_url?: string;
  cover_image_url?: string;
  legal_form?: string;
  bank_account?: string;
  contacts?: string;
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
  // Что нашла автопроверка текста.
  flags?: string[];
  // Поля жалобы.
  kind?: "product" | "shop" | "review";
  comment?: string;
  resolution?: string;
  target_name?: string;
  target_text?: string;
  target_product_id?: number | null;
  shop_id?: number | null;
};
const flagNames: Record<string, string> = {
  phone: "телефон",
  email: "почта",
  link: "ссылка",
  messenger: "мессенджер",
  obscene: "грубые слова",
  prohibited: "запрещённые товары",
};
const kindNames = { product: "Товар", shop: "Магазин", review: "Отзыв" };
function Flags({ item }: { item: Item }) {
  if (!item.flags?.length) return null;
  return (
    <span className="admin-flags">
      Проверьте: {item.flags.map((flag) => flagNames[flag] ?? flag).join(", ")}
    </span>
  );
}
const shopFields: [keyof Item, string][] = [
  ["name", "Название"],
  ["description", "Описание"],
  ["phone", "Телефон"],
  ["email", "Почта магазина"],
  ["address", "Адрес"],
  ["contacts", "Контакты"],
  ["legal_form", "Форма"],
  ["legal_name", "Юридическое название"],
  ["tax_id", "ИНН"],
  ["bank_account", "Расчётный счёт"],
];
const shopImages: [keyof Item, string][] = [
  ["logo_url", "Логотип"],
  ["hero_image_url", "Картинка на главной"],
  ["footer_image_url", "Картинка в нижнем блоке"],
];
const decisionNames: Record<string, string> = {
  approved: "одобрено",
  published: "одобрено",
  rejected: "отклонено",
  changes_rejected: "изменения отклонены",
  blocked: "заблокировано",
};
const titles: Record<string, string> = {
  moderation: "Модерация",
  complaints: "Жалобы",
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
const complaintStatuses: Record<string, string> = {
  pending: "Новая",
  accepted: "Принята",
  dismissed: "Отклонена",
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
      ? tab
      : section;
  // Ответ для прежней вкладки не должен попасть в новую.
  const current = useRef(resource);
  useEffect(() => {
    current.current = resource;
  }, [resource]);
  const load = useCallback(async () => {
    if (section === "assistant") return;
    try {
      const data = await all<Item>("/admin/" + resource);
      if (current.current === resource) setItems(data);
    } catch (e) {
      if (current.current === resource)
        setError(
          e instanceof Error ? e.message : "Не удалось загрузить данные.",
        );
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
      const version = selected.content_version;
      if (resource === "users")
        await api("/admin/users/" + selected.id, {
          method: "PATCH",
          body: JSON.stringify({
            role: data.get("role"),
            is_blocked: data.get("blocked") === "on",
          }),
        });
      else if (["reviews", "collections", "complaints"].includes(resource))
        await api("/admin/" + resource + "/" + selected.id, {
          method: "PATCH",
          body: JSON.stringify({ status: decision, reason, version }),
        });
      else if (resource === "shops" && section === "shops")
        await api("/admin/shops/" + selected.id + "/status", {
          method: "PATCH",
          body: JSON.stringify({ status: decision, reason, version }),
        });
      else
        await api("/admin/" + resource + "/" + selected.id + "/moderate", {
          method: "POST",
          body: JSON.stringify({ decision, reason, version }),
        });
      setSelected(null);
      setNotice("Изменения сохранены.");
      await load();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось сохранить решение.",
      );
      if (e instanceof ApiError && e.status === 409) {
        // Автор изменил запись: закрываем старую версию и показываем свежую.
        setSelected(null);
        await load();
      }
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
        item.target_name,
        item.comment,
      ]
        .join(" ")
        .toLocaleLowerCase("ru-RU")
        .includes(query.trim().toLocaleLowerCase("ru-RU")),
  );
  function open(item: Item, next = "") {
    setSelected(item);
    setDecision(
      next || (item.status === "pending" || item.pending_changes ? "" : (item.status ?? "")),
    );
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
                ["shops", "Магазины"],
                ["collections", "Подборки"],
              ].map(([value, label]) => (
                <button
                  key={value}
                  aria-pressed={tab === value}
                  onClick={() => {
                    if (value === tab) return;
                    setTab(value);
                    setStatus("");
                    setItems([]);
                    setSelected(null);
                    setError("");
                    setNotice("");
                    setLoading(true);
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
              ) : resource === "complaints" ? (
                Object.entries(complaintStatuses).map(([key, label]) => (
                  <option value={key} key={key}>
                    {label}
                  </option>
                ))
              ) : (
                Object.entries(statusNames)
                  .filter(([key]) =>
                    resource === "products"
                      ? ["pending", "published", "rejected", "draft"].includes(
                          key,
                        )
                      : resource === "reviews" || resource === "collections"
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
                    : resource === "complaints"
                      ? ["Объект", "Причина", "Комментарий", "Дата", "Статус", ""]
                    : resource === "reviews"
                      ? ["Товар", "Автор", "Оценка", "Отзыв", "Статус", ""]
                      : resource === "collections"
                        ? ["Подборка", "Магазин", "Товары", "Создана", "Статус", ""]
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
                        <Flags item={item} />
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
                  ) : resource === "complaints" ? (
                    <>
                      <td>
                        <button className="text-left" onClick={() => open(item)}>
                          {kindNames[item.kind ?? "product"]}: {item.target_name}
                        </button>
                      </td>
                      <td>{complaintReasons[item.reason ?? ""]}</td>
                      <td className="admin-review-text">{item.comment}</td>
                      <td>{date(item.created_at)}</td>
                    </>
                  ) : resource === "reviews" ? (
                    <>
                      <td>{item.product_name}</td>
                      <td>{item.author}</td>
                      <td>{item.rating} / 5</td>
                      <td className="admin-review-text">
                        {item.body}
                        <Flags item={item} />
                      </td>
                    </>
                  ) : resource === "collections" ? (
                    <>
                      <td>
                        <button onClick={() => open(item)}>{item.name}</button>
                        <Flags item={item} />
                      </td>
                      <td>{item.shop_name}</td>
                      <td>{item.products_count}</td>
                      <td>{date(item.created_at)}</td>
                    </>
                  ) : (
                    <>
                      <td>
                        <button onClick={() => open(item)}>{item.name}</button>
                        <Flags item={item} />
                      </td>
                      <td>
                        {item.owner_email}
                        {item.owner_blocked && " (заблокирован)"}
                      </td>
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
                          : item.status === "pending" || item.pending_changes
                            ? "orange"
                            : "green"
                      }
                    >
                      {resource === "users"
                        ? item.is_blocked
                          ? "Заблокирован"
                          : "Активен"
                        : item.status === "approved" && item.pending_changes
                          ? "Есть изменения"
                          : ((resource === "complaints"
                              ? complaintStatuses
                              : statusNames)[item.status ?? ""] ?? item.status)}
                    </Badge>
                  </td>
                  <td>
                    <RowMenu
                      label={
                        "Действия: " +
                        (item.name ?? item.target_name ?? item.email ?? item.id)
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
                      {!["users", "complaints"].includes(resource) &&
                        item.status !== "draft" && (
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
                : resource === "collections"
                  ? "Проверка подборки"
                  : resource === "complaints"
                    ? "Проверка жалобы"
                  : "Проверка отзыва"
        }
        description={
          selected?.name ??
          selected?.target_name ??
          selected?.email ?? selected?.product_name ?? ""
        }
      >
        {selected && (
          <form className="admin-detail" onSubmit={action}>
            <Flags item={selected} />
            {resource === "complaints" && (
              <>
                <dl className="admin-detail-list">
                  {[
                    ["Жалоба на", kindNames[selected.kind ?? "product"].toLowerCase()],
                    ["Причина", complaintReasons[selected.reason ?? ""]],
                    ["Комментарий", selected.comment || "Нет"],
                    ["От кого", selected.author || "Гость"],
                    ["Текст", selected.target_text || "Нет"],
                  ].map(([label, value]) => (
                    <div key={label}>
                      <dt>{label}</dt>
                      <dd className="whitespace-pre-line break-words">{value}</dd>
                    </div>
                  ))}
                </dl>
                <a
                  className="text-primary underline"
                  target="_blank"
                  rel="noreferrer"
                  href={
                    selected.kind === "shop"
                      ? "/catalog/home?shop=" + selected.shop_id
                      : "/catalog/" + selected.target_product_id
                  }
                >
                  Открыть на витрине
                </a>
                {selected.status !== "pending" && (
                  <p className="seller-muted">
                    {complaintStatuses[selected.status ?? ""]}
                    {selected.resolution && ": " + selected.resolution}
                  </p>
                )}
              </>
            )}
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
                <p className="whitespace-pre-line break-words">
                  {selected.description || "Описания нет"}
                </p>
                {selected.details && (
                  <div>
                    <h3 className="font-medium">Подробное описание</h3>
                    <p className="whitespace-pre-line break-words">
                      {selected.details}
                    </p>
                  </div>
                )}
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
                  {[
                    ["Магазин", selected.shop_name],
                    ["Категория", selected.category_name],
                    ["Бренд", selected.brand],
                    ["Теги", selected.tags],
                    [
                      "Варианты",
                      selected.variant_rows?.length
                        ? selected.variant_rows
                            .map(
                              (row) =>
                                [row.color, row.size].filter(Boolean).join(" ") +
                                " — " +
                                formatPrice(row.price) +
                                ", " +
                                row.stock +
                                " шт.",
                            )
                            .join("; ")
                        : selected.variants,
                    ],
                  ].map(([label, value]) => (
                    <div key={label}>
                      <dt>{label}</dt>
                      <dd>{value || "Не указано"}</dd>
                    </div>
                  ))}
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
              <>
                {selected.pending_changes && (
                  <p className="rounded-lg border p-3">
                    Продавец изменил профиль. Покупатели видят прежнюю версию,
                    новая отмечена словом «Станет».
                  </p>
                )}
                <div className="admin-product-images">
                  {shopImages.map(([key, label]) => {
                    const before = String(selected[key] ?? "");
                    const after = selected.pending_changes?.[key];
                    return [before, after].map(
                      (url, i) =>
                        url && (
                          <figure key={key + i}>
                            <ProductThumbnail photo={url} name={label} />
                            <figcaption className="seller-muted text-xs">
                              {label}
                              {i === 1 && " (станет)"}
                            </figcaption>
                          </figure>
                        ),
                    );
                  })}
                </div>
                <dl className="admin-detail-list">
                  <div>
                    <dt>Владелец</dt>
                    <dd>
                      {selected.owner_email}
                      {selected.owner_blocked && " (заблокирован)"}
                    </dd>
                  </div>
                  {shopFields.map(([key, label]) => {
                    const after = selected.pending_changes?.[key];
                    return (
                      <div key={key}>
                        <dt>{label}</dt>
                        <dd className="whitespace-pre-line">
                          {String(selected[key] || "Не указано")}
                          {after !== undefined && (
                            <strong className="block">
                              Станет: {after || "пусто"}
                            </strong>
                          )}
                        </dd>
                      </div>
                    );
                  })}
                </dl>
              </>
            )}
            {resource === "reviews" && (
              <p>
                {selected.rating} / 5 · {selected.author}
                <br />
                {selected.body}
              </p>
            )}
            {resource === "collections" && (
              <>
                {selected.cover_image_url && (
                  <div className="admin-product-images">
                    <ProductThumbnail
                      photo={selected.cover_image_url}
                      name="Обложка"
                    />
                  </div>
                )}
                <p className="whitespace-pre-line break-words">
                  {selected.description || "Описания нет"}
                </p>
              </>
            )}
            {selected.last_decision && (
              <p className="seller-muted">
                Прошлое решение: {date(selected.last_decision.created_at)},{" "}
                {decisionNames[selected.last_decision.decision] ??
                  selected.last_decision.decision}
                {selected.last_decision.reason &&
                  ". Причина: " + selected.last_decision.reason}
              </p>
            )}
            {(resource === "reviews" || resource === "collections") &&
              selected.reason && (
                <p className="seller-muted">
                  Прошлая причина отказа: {selected.reason}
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
            ) : resource === "complaints" && selected.status !== "pending" ? null : (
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
                    {resource === "complaints" ? (
                      <>
                        <option value="accepted">
                          {selected.kind === "shop"
                            ? "Принять: заблокировать магазин"
                            : selected.kind === "review"
                              ? "Принять: снять отзыв"
                              : "Принять: снять товар"}
                        </option>
                        <option value="dismissed">Отклонить жалобу</option>
                      </>
                    ) : (
                    <option
                      value={resource === "shops" ? "approved" : "published"}
                    >
                      Одобрить
                    </option>
                    )}
                    {resource !== "complaints" && (section !== "shops" || selected.pending_changes) && (
                      <option value="rejected">
                        {selected.pending_changes
                          ? "Отклонить изменения"
                          : "Отклонить"}
                      </option>
                    )}
                    {section === "shops" && (
                      <option value="blocked">Заблокировать</option>
                    )}
                  </SelectField>
                </label>
                {["rejected", "blocked", "accepted"].includes(decision) && (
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
              {(resource !== "complaints" || selected.status === "pending") && (
                <Button disabled={pending}>
                  {pending ? "Сохранение..." : "Сохранить"}
                </Button>
              )}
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
          <Panel title="Системный промпт">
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
