"use client";
import Image from "next/image";
import { useRef, useState, type ChangeEvent } from "react";
import { ImagePlus, X } from "lucide-react";
import { readImage } from "@/lib/read-image";
export function SellerImagePicker({
  label,
  value,
  onChange,
  disabled,
  onError,
  onReadingChange,
  square = false,
  showReplace = false,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  onError: (message: string) => void;
  onReadingChange?: (value: boolean) => void;
  square?: boolean;
  showReplace?: boolean;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [reading, setReading] = useState(false);
  async function select(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    setReading(true);
    onReadingChange?.(true);
    try {
      onChange(await readImage(file));
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : "Не удалось прочитать изображение.",
      );
    } finally {
      setReading(false);
      onReadingChange?.(false);
    }
  }
  return (
    <div className={"seller-image-picker" + (square ? " is-square" : "")}>
      <button
        type="button"
        className={"seller-image-preview" + (square ? " is-square" : "")}
        aria-label={"Загрузить: " + label}
        disabled={disabled || reading}
        onClick={() => input.current?.click()}
      >
        {value ? (
          <Image src={value} alt={label} fill unoptimized />
        ) : (
          <ImagePlus size={24} />
        )}
      </button>
      <div>
        <strong>{label}</strong>
        <small>{reading ? "Чтение файла..." : "PNG, JPG или WebP"}</small>
        {showReplace && (
          <button type="button" className="seller-image-replace" disabled={disabled || reading} onClick={() => input.current?.click()}>
            <ImagePlus size={14} />
            {value ? "Заменить" : "Загрузить"}
          </button>
        )}
        {value && (
          <button
            type="button"
            disabled={disabled || reading}
            aria-label={"Убрать: " + label}
            onClick={() => onChange("")}
          >
            <X size={14} />
            Убрать
          </button>
        )}
      </div>
      <input
        ref={input}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        className="sr-only"
        aria-label={"Файл: " + label}
        disabled={disabled || reading}
        onChange={select}
      />
    </div>
  );
}
