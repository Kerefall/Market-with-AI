"use client";
import { SelectField } from "@/components/ui/select";
import { useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { ReportButton } from "./report-button";
import { useMarket } from "@/lib/market-store";
type Review = {
  id: number;
  rating: number;
  body: string;
  author: string;
  created_at: string;
  status?: string;
  reason?: string;
};
type Data = {
  items: Review[];
  average: number;
  count: number;
  can_review: boolean;
  mine: Review | null;
};
type Summary = { summary: string | null; provider?: string; count: number };
export function ProductReviews({ id }: { id: string }) {
  const { user } = useMarket();
  const userId = user?.id;
  const [data, setData] = useState<Data | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [pending, setPending] = useState(false);
  const [revision, setRevision] = useState(0);
  const [summaryResult, setSummary] = useState<{
    id: string;
    revision: number;
    data: Summary;
  } | null>(null);
  const summary =
    summaryResult?.id === id && summaryResult.revision === revision
      ? summaryResult.data
      : null;
  useEffect(() => {
    const controller = new AbortController();
    api<Summary>("/catalog/products/" + id + "/reviews/summary", {
      signal: controller.signal,
    })
      .then((result) => {
        if (!controller.signal.aborted)
          setSummary({ id, revision, data: result });
      })
      .catch(() => {});
    return () => controller.abort();
  }, [id, revision]);
  useEffect(() => {
    const controller = new AbortController();
    api<Data>("/catalog/products/" + id + "/reviews", {
      signal: controller.signal,
    })
      .then(setData)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [id, userId, revision]);
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    setPending(true);
    setError("");
    try {
      await api("/catalog/products/" + id + "/reviews", {
        method: "POST",
        body: JSON.stringify({
          rating: Number(form.get("rating")),
          body: form.get("body"),
        }),
      });
      setNotice("Отзыв отправлен на модерацию.");
      setRevision((v) => v + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось отправить отзыв.");
    } finally {
      setPending(false);
    }
  }
  return (
    <section className="shop-reviews">
      <h2 className="shop-section-title">
        Отзывы {data?.count ? `· ${data.average.toFixed(1)} / 5` : ""}
      </h2>
      {summary?.summary && (
        <article className="shop-review-summary">
          <strong>
            {summary.provider === "mock"
              ? "Сводка оценок"
              : "Кратко об отзывах"}
          </strong>
          <p>{summary.summary}</p>
        </article>
      )}
      {error && (
        <p role="alert" className="shop-field-error">
          {error}
        </p>
      )}
      {data?.items.length ? (
        data.items.map((item) => (
          <article key={item.id}>
            <strong>
              {item.author} · {item.rating} / 5
            </strong>
            <time>{new Date(item.created_at).toLocaleDateString("ru-RU")}</time>
            <p>{item.body}</p>
            <ReportButton kind="review" id={item.id} />
          </article>
        ))
      ) : (
        <p className="shop-muted">Отзывов пока нет</p>
      )}
      {data?.can_review && (
        <form key={data.mine?.id ?? "new"} onSubmit={save}>
          <h3>{data.mine ? "Ваш отзыв" : "Оставить отзыв"}</h3>
          {data.mine && (
            <p className="shop-muted">
              {data.mine.status === "pending"
                ? "На модерации"
                : data.mine.status === "rejected"
                  ? "Отклонён: " + data.mine.reason
                  : "Опубликован"}
            </p>
          )}
          <label className="shop-form-field">
            Оценка
            <SelectField
              name="rating"
              required
              className="shop-select"
              defaultValue={data.mine?.rating ?? 5}
            >
              {[5, 4, 3, 2, 1].map((value) => (
                <option key={value} value={value}>
                  {value} / 5
                </option>
              ))}
            </SelectField>
          </label>
          <label className="shop-form-field">
            Отзыв
            <Textarea
              name="body"
              required
              maxLength={2000}
              defaultValue={data.mine?.body}
            />
          </label>
          <Button disabled={pending}>
            {pending ? "Отправка..." : "Отправить отзыв"}
          </Button>
        </form>
      )}
      {notice && <p role="status">{notice}</p>}
    </section>
  );
}
