"use client";

import { Sparkles } from "lucide-react";
import { useId, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { LucyStatus, type LucyState } from "./lucy-status";

// Описание магазина. Название берётся из поля name той же формы.
export function ShopDescription({
  defaultValue,
  isNew = false,
}: {
  defaultValue?: string;
  isNew?: boolean;
}) {
  const id = useId();
  const field = useRef<HTMLTextAreaElement>(null);
  const [state, setState] = useState<LucyState>();
  async function write() {
    const area = field.current;
    const input = area?.form?.elements.namedItem("name");
    const name = input instanceof HTMLInputElement ? input.value.trim() : "";
    if (!area) return;
    if (!name) {
      setState({ text: "Сначала укажите название магазина.", error: true });
      return;
    }
    setState({ text: "Люся пишет описание...", pending: true });
    try {
      const result = await api<{ description: string }>("/ai/shop", {
        method: "POST",
        body: JSON.stringify({ name, description: area.value, new: isNew }),
      });
      area.value = result.description;
      setState({ text: "Готово. Проверьте текст и сохраните." });
    } catch (e) {
      setState({
        text: e instanceof Error ? e.message : "Не удалось получить описание.",
        error: true,
      });
    }
  }
  return (
    <div className="seller-field seller-field-wide">
      <label htmlFor={id}>Описание</label>
      <Textarea
        id={id}
        ref={field}
        name="description"
        defaultValue={defaultValue}
        maxLength={1000}
        placeholder="Введите пару слов или попросите Люсю"
        readOnly={state?.pending}
        className={state?.pending ? "lucy-writing" : ""}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Button
          type="button"
          size="sm"
          variant="secondary"
          disabled={state?.pending}
          onClick={write}
        >
          <Sparkles size={15} />
          Написать с Люсей
        </Button>
        <LucyStatus state={state} />
      </div>
    </div>
  );
}
