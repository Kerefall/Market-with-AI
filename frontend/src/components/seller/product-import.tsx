"use client";
import { useState, type ChangeEvent } from "react";
import { FileSpreadsheet } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectField } from "@/components/ui/select";
import {
  formatPrice,
  importProduct,
  notifyMarketChange,
  useMarket,
} from "@/lib/market-store";
import {
  importTemplate,
  parseProducts,
  type ImportRow,
} from "@/lib/product-import";
import { FormDialog } from "./seller-ui";

export function ProductImport() {
  const { categories, categoryOptions } = useMarket();
  const [open, setOpen] = useState(false);
  const [rows, setRows] = useState<ImportRow[]>([]);
  const [status, setStatus] = useState<"draft" | "pending">("draft");
  const [done, setDone] = useState<number | null>(null);
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState("");
  const valid = rows.filter((row) => !row.error);

  function reset() {
    setRows([]);
    setDone(null);
    setError("");
  }
  async function choose(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    reset();
    if (file.size > 5_000_000) {
      setError("Таблица больше 5 МБ. Разделите её на части.");
      return;
    }
    try {
      setRows(
        await parseProducts(new Uint8Array(await file.arrayBuffer()), categories),
      );
    } catch (error) {
      setError(
        error instanceof Error && /[а-я]/i.test(error.message)
          ? error.message
          : "Не удалось прочитать таблицу. Сохраните её как .xlsx или .csv.",
      );
    }
  }
  function template() {
    const link = document.createElement("a");
    link.href = URL.createObjectURL(
      new Blob([importTemplate(categories[0] ?? "")], { type: "text/csv" }),
    );
    link.download = "tovary.csv";
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  }
  async function save() {
    setProgress(0);
    let saved = 0;
    const failed: ImportRow[] = [];
    for (const [index, row] of valid.entries()) {
      try {
        await importProduct(row, categoryOptions, status);
        saved++;
      } catch (error) {
        failed.push({
          ...row,
          error: error instanceof Error ? error.message : "Не удалось сохранить",
        });
      }
      setProgress(index + 1);
    }
    // Остаются только строки, которые не загрузились: повтор не создаст дублей.
    setRows([...rows.filter((row) => row.error), ...failed]);
    setDone(saved);
    setProgress(null);
    notifyMarketChange();
  }
  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          reset();
          setOpen(true);
        }}
      >
        <FileSpreadsheet size={16} />
        Загрузить из Excel
      </Button>
      <FormDialog
        open={open}
        onOpenChange={(next) => {
          if (progress === null) setOpen(next);
        }}
        title="Загрузка товаров из Excel"
        description="Подойдут файлы .xlsx и .csv. Обязательные столбцы: Название, Категория, Цена, Остаток."
      >
        <div className="mt-4 grid gap-4">
          <div className="flex flex-wrap gap-2">
            <Button asChild>
              <label className="cursor-pointer">
                Выбрать файл
                <input
                  type="file"
                  className="sr-only"
                  accept=".xlsx,.csv"
                  disabled={progress !== null}
                  onChange={choose}
                />
              </label>
            </Button>
            <Button variant="outline" onClick={template}>
              Скачать образец
            </Button>
          </div>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          {done !== null && (
            <p role="status">
              Загружено товаров: {done}.
              {done > 0 && " Добавьте к ним фотографии в карточках."}
            </p>
          )}
          {rows.length > 0 && (
            <>
              {done === null && (
                <p>
                  Готовы к загрузке: {valid.length} из {rows.length}
                </p>
              )}
              <ul className="max-h-64 divide-y overflow-y-auto rounded-lg border text-sm">
                {rows.map((row) => (
                  <li key={row.line} className="p-2">
                    <span className="seller-muted">Строка {row.line}. </span>
                    {row.name || "Без названия"}
                    {row.error ? (
                      <span className="block text-destructive">{row.error}</span>
                    ) : (
                      <span className="seller-muted block">
                        {row.category}, {formatPrice(row.price)}, {row.stock} шт.
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}
          {valid.length > 0 && (
            <>
              <label className="seller-field">
                После загрузки
                <SelectField
                  className="seller-select"
                  value={status}
                  disabled={progress !== null}
                  onChange={(event) =>
                    setStatus(event.target.value as "draft" | "pending")
                  }
                >
                  <option value="draft">Сохранить как черновики</option>
                  <option value="pending">Отправить на модерацию</option>
                </SelectField>
              </label>
              <Button disabled={progress !== null} onClick={save}>
                {progress === null
                  ? "Загрузить товары: " + valid.length
                  : "Загрузка: " + progress + " из " + valid.length}
              </Button>
            </>
          )}
        </div>
      </FormDialog>
    </>
  );
}
