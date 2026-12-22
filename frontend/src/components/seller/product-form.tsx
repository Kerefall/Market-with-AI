"use client";
import { SelectField } from "@/components/ui/select";

import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, type ChangeEvent, type FormEvent } from "react";
import {
  ArrowLeft,
  Bot,
  Check,
  ChevronDown,
  Grid2X2,
  ImageIcon,
  Plus,
  Sparkles,
  Trash2,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { categoryTree, saveProduct, useMarket, type Product } from "@/lib/market-store";
import { api } from "@/lib/api";
import { readImage } from "@/lib/read-image";
import { Panel } from "./seller-ui";
import { LucyStatus, type LucyState } from "./lucy-status";

type Attribute = NonNullable<Product["attributes"]>[number];
type Variant = NonNullable<Product["variantRows"]>[number];

type CardAdvice = {
  tips: string[];
  category: string;
  attributes: { name: string; value: string }[];
  keywords: string[];
};
// Где показать ответ Люси: рядом с той кнопкой, которую нажали.
type Place = "description" | "banner" | "quality" | "help" | "price";

const clothingFields = [
  { name: "Пол", values: ["Мужской", "Женский", "Унисекс"] },
  { name: "Сезон", values: ["Зима", "Весна", "Лето", "Осень", "Всесезонный"] },
  {
    name: "Состав",
    values: ["Хлопок 100%", "Полиэстер", "Шерсть", "Смешанный"],
  },
  {
    name: "Тип изделия",
    values: ["Куртка", "Футболка", "Рубашка", "Брюки", "Платье"],
  },
];

export function ProductForm({ product }: { product?: Product }) {
  const router = useRouter();
  const { categoryOptions } = useMarket();
  const categoryList = categoryTree(categoryOptions);
  // Список товаров обновляется в фоне, а форма хранит то, что продавец увидел при открытии.
  const [initial] = useState(product);
  const [saving, setSaving] = useState(false);
  const [lucy, setLucy] = useState<LucyState & { place: Place }>();
  const aiPending = Boolean(lucy?.pending);
  const [writing, setWriting] = useState(false);
  const [advice, setAdvice] = useState<CardAdvice>();
  const attributesPanel = useRef<HTMLDivElement>(null);
  const status = (place: Place) => (
    <LucyStatus state={lucy?.place === place ? lucy : undefined} />
  );
  const fileInput = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(product?.name ?? "");
  const [category, setCategory] = useState(product?.category ?? "");
  const [brand, setBrand] = useState(product?.brand ?? "");
  const [details, setDetails] = useState(product?.details ?? "");
  const [tags, setTags] = useState(product?.tags ?? "");
  const [basePrice, setBasePrice] = useState(String(product?.price ?? ""));
  const [cost, setCost] = useState(String(product?.cost ?? ""));
  const [baseStock, setBaseStock] = useState(String(product?.stock ?? 0));
  const [sku, setSku] = useState(product?.sku ?? "");
  const [legacyVariants, setLegacyVariants] = useState(product?.variants ?? "");
  const [description, setDescription] = useState(product?.description ?? "");
  const [photos, setPhotos] = useState<string[]>(
    product?.images?.length
      ? product.images
      : product?.photo
        ? [product.photo]
        : [],
  );
  const [selectedPhoto, setSelectedPhoto] = useState(0);
  const [readingPhoto, setReadingPhoto] = useState(false);
  const [attributes, setAttributes] = useState<Attribute[]>(
    product?.attributes ?? [],
  );
  const [attributeTab, setAttributeTab] = useState("Обязательные");
  const [showAllAttributes, setShowAllAttributes] = useState(false);
  const [variants, setVariants] = useState<Variant[]>(
    product?.variantRows ?? [],
  );
  const [variantMode, setVariantMode] = useState<"single" | "combination">(
    "combination",
  );
  const [selectedVariants, setSelectedVariants] = useState<string[]>([]);
  const [priceSuggestion, setPriceSuggestion] = useState("");
  const [error, setError] = useState("");

  async function fillPhoto() {
    if (!photos[selectedPhoto]) {
      setLucy({ place: "help", text: "Сначала добавьте фотографию товара.", error: true });
      return;
    }
    setLucy({ place: "help", text: "Люся рассматривает фото...", pending: true });
    setWriting(true);
    try {
      const response = await fetch(photos[selectedPhoto]);
      const blob = await response.blob();
      const data = await readImage(
        new File([blob], "product", { type: blob.type }),
        true,
      );
      const result = await api<{
        name: string;
        description: string;
        attributes: { name: string; value: string }[];
      }>("/ai/photo", {
        method: "POST",
        body: JSON.stringify({ image: data }),
      });
      if (!name.trim()) setName(result.name);
      setDescription(result.description);
      setAttributes((current) => [
        ...current,
        ...result.attributes
          .filter(
            (attr) =>
              attr.name.trim() &&
              !current.some((existing) => existing.name === attr.name),
          )
          .map((attr) => ({ ...attr, group: "Дополнительные" })),
      ]);
      if (result.attributes.length) setAttributeTab("Дополнительные");
      setLucy({
        place: "help",
        text: "Готово: описание и характеристики заполнены по фото. Проверьте их перед сохранением.",
      });
    } catch (e) {
      setLucy({
        place: "help",
        text: e instanceof Error ? e.message : "Не удалось распознать фотографию.",
        error: true,
      });
    } finally {
      setWriting(false);
    }
  }
  async function changePhotos(event: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(event.target.files ?? []);
    event.target.value = "";
    if (!files.length) return;
    if (files.length + photos.length > 5) {
      setError("Можно добавить не больше 5 фото.");
      return;
    }
    setError("");
    setReadingPhoto(true);
    try {
      const added = await Promise.all(files.map((file) => readImage(file)));
      setPhotos((current) => Array.from(new Set([...current, ...added])));
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось загрузить фото.",
      );
    } finally {
      setReadingPhoto(false);
    }
  }

  function removePhoto(index: number) {
    setPhotos((current) => current.filter((_, position) => position !== index));
    setSelectedPhoto(0);
  }

  function attributeValue(field: string) {
    return (
      attributes.find((attribute) => attribute.name === field)?.value ?? ""
    );
  }

  function setAttribute(field: string, value: string, group = "Обязательные") {
    setAttributes((current) => {
      const found = current.some((attribute) => attribute.name === field);
      return found
        ? current.map((attribute) =>
            attribute.name === field ? { ...attribute, value } : attribute,
          )
        : [...current, { name: field, value, group }];
    });
  }

  function addVariant() {
    setVariants((current) => [
      ...current,
      {
        id: crypto.randomUUID(),
        color: "",
        size: "",
        sku: "",
        price: Number(basePrice) || 0,
        stock: current.length ? 0 : Number(baseStock) || 0,
      },
    ]);
  }

  function changeVariant(id: string, patch: Partial<Variant>) {
    setVariants((current) =>
      current.map((variant) =>
        variant.id === id ? { ...variant, ...patch } : variant,
      ),
    );
  }

  async function categoryId() {
    const items = await api<{ id: number; name: string }[]>(
      "/catalog/categories",
    );
    return items.find((item) => item.name === category)?.id;
  }

  async function proposeDescription(
    place: Place,
    extra: Partial<CardAdvice> = {},
    done = "Готово, описание написано. Проверьте текст.",
  ) {
    if (!name.trim()) {
      setLucy({ place, text: "Сначала укажите название товара.", error: true });
      return;
    }
    setLucy({ place, text: "Люся пишет описание...", pending: true });
    setWriting(true);
    try {
      const result = await api<{ description: string }>("/ai/description", {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          category_id: await categoryId(),
          attributes: (extra.attributes ?? attributes).filter(
            (item) => item.name && item.value,
          ),
          keywords: extra.keywords ?? tagList(),
        }),
      });
      setDescription(result.description);
      setLucy({ place, text: done });
    } catch (error) {
      setLucy({
        place,
        text:
          error instanceof Error
            ? error.message
            : "Не удалось получить описание.",
        error: true,
      });
    } finally {
      setWriting(false);
    }
  }

  function tagList() {
    return tags
      .split(",")
      .map((tag) => tag.trim())
      .filter(Boolean);
  }

  // Люся разбирает карточку: советы, категория, характеристики и ключевые слова.
  async function askCard(place: Place, text: string) {
    if (!name.trim()) {
      setLucy({ place, text: "Сначала укажите название товара.", error: true });
      return;
    }
    setLucy({ place, text, pending: true });
    try {
      const result = await api<CardAdvice>("/ai/card", {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          category_id: await categoryId(),
          brand,
          description,
          attributes: attributes.map(({ name, value }) => ({ name, value })),
          keywords: tagList(),
          photos: photos.length,
          price: Number(basePrice) || 0,
        }),
      });
      setLucy(undefined);
      return result;
    } catch (error) {
      setLucy({
        place,
        text: error instanceof Error ? error.message : "Люся не ответила.",
        error: true,
      });
    }
  }

  // Заполненное продавцом не трогаем: дописываем только пустое и новое.
  function applyAdvice(result: CardAdvice) {
    const key = (value: string) => value.trim().toLowerCase();
    const nextAttributes = attributes.map((item) => {
      const found = result.attributes.find((a) => key(a.name) === key(item.name));
      return found && !item.value.trim() ? { ...item, value: found.value } : item;
    });
    for (const item of result.attributes)
      if (!nextAttributes.some((a) => key(a.name) === key(item.name)))
        nextAttributes.push({ ...item, group: "Рекомендуемые" });
    const nextTags = [...tagList()];
    for (const word of result.keywords)
      if (!nextTags.includes(word) && [...nextTags, word].join(", ").length <= 300)
        nextTags.push(word);
    setAttributes(nextAttributes);
    setTags(nextTags.join(", "));
    if (!category && result.category) setCategory(result.category);
    if (result.attributes.length) {
      setAttributeTab("Рекомендуемые");
      attributesPanel.current?.scrollIntoView({ behavior: "smooth", block: "start" });
    }
    return { attributes: nextAttributes, keywords: nextTags };
  }

  async function pickAttributes() {
    const result = await askCard("help", "Люся подбирает характеристики...");
    if (!result) return;
    applyAdvice(result);
    const blank = result.attributes.filter((item) => !item.value).length;
    setLucy({
      place: "help",
      text: result.attributes.length
        ? "Готово, добавлено характеристик: " +
          result.attributes.length +
          (blank ? ". Пустые значения впишите сами: Люся их не знает." : ". Проверьте значения.")
        : "Новых характеристик не нашлось.",
    });
  }

  async function checkQuality() {
    setAdvice(undefined);
    const result = await askCard("quality", "Люся изучает карточку...");
    if (result) setAdvice(result);
  }

  async function applyRecommendation() {
    if (!advice) return;
    const extra = applyAdvice(advice);
    setAdvice(undefined);
    const done = "Готово. Проверьте характеристики и текст перед сохранением.";
    // Готовое описание не переписываем.
    if (description.trim().length < 150)
      await proposeDescription("quality", extra, done);
    else setLucy({ place: "quality", text: done });
  }

  async function proposePrice() {
    if (!name.trim() || !category) {
      setLucy({ place: "price", text: "Сначала укажите название и категорию товара.", error: true });
      return;
    }
    setPriceSuggestion("");
    setLucy({ place: "price", text: "Люся сравнивает цены...", pending: true });
    try {
      const result = await api<{
        similar_count: number;
        min: number;
        max: number;
        suggested_price: number;
        explanation: string;
      }>("/ai/price", {
        method: "POST",
        body: JSON.stringify({
          name,
          category_id: await categoryId(),
          description,
          ...(/^\d+$/.test(product?.id ?? "")
            ? { product_id: Number(product?.id) }
            : {}),
        }),
      });
      setPriceSuggestion(
        result.similar_count
          ? "Рекомендуемая цена: " +
              result.suggested_price.toLocaleString("ru-RU") +
              " ₽. " +
              result.explanation
          : result.explanation,
      );
      setLucy(undefined);
    } catch (error) {
      setLucy({
        place: "price",
        text:
          error instanceof Error
            ? error.message
            : "Не удалось получить рекомендацию.",
        error: true,
      });
    }
  }

  const checks = [
    {
      label:
        photos.length >= 3
          ? "Фотографии добавлены"
          : "Добавьте ещё " + (3 - photos.length) + " фото",
      done: photos.length >= 3,
    },
    { label: "Заполните описание", done: Boolean(description.trim()) },
    { label: "Выберите категорию", done: Boolean(category) },
    {
      label: "Укажите цену",
      done:
        variants.length > 0
          ? variants.every(
              (variant) => Number.isFinite(variant.price) && variant.price >= 0,
            )
          : basePrice.trim() !== "" &&
            Number.isFinite(Number(basePrice)) &&
            Number(basePrice) >= 0,
    },
  ];
  const score = checks.filter((check) => check.done).length * 25;
  const visibleAttributes = attributes.filter(
    (attribute) =>
      attribute.group === attributeTab &&
      !clothingFields.some((field) => field.name === attribute.name),
  );

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (!name.trim() || !category) {
      setError("Укажите название и категорию товара.");
      return;
    }
    const price = variants.length
      ? Math.min(...variants.map((variant) => variant.price))
      : Number(basePrice);
    const stock = variants.length
      ? variants.reduce((sum, variant) => sum + variant.stock, 0)
      : Number(baseStock);
    if (
      !Number.isFinite(price) ||
      price < 0 ||
      !Number.isSafeInteger(stock) ||
      stock < 0 ||
      variants.some(
        (variant) =>
          !Number.isFinite(variant.price) ||
          variant.price < 0 ||
          !Number.isSafeInteger(variant.stock) ||
          variant.stock < 0,
      )
    ) {
      setError("Проверьте цену и остаток.");
      return;
    }
    const submitter = (event.nativeEvent as SubmitEvent).submitter;
    const requestedStatus = submitter?.getAttribute("value");
    const status =
      requestedStatus === "draft"
        ? "draft"
        : requestedStatus === "pending"
          ? "pending"
          : (product?.status ?? "draft");
    const primaryPhoto = photos[selectedPhoto] ?? photos[0] ?? "";
    setSaving(true);
    try {
      await saveProduct({
        ...product,
        id: product?.id ?? crypto.randomUUID(),
        name: name.trim(),
        category,
        brand: brand.trim(),
        description: description.trim(),
        sku: sku.trim(),
        photo: primaryPhoto,
        images: primaryPhoto
          ? [primaryPhoto, ...photos.filter((photo) => photo !== primaryPhoto)]
          : [],
        details: details.trim(),
        tags: tags.trim(),
        variants: variants.length
          ? variants
              .map((variant) =>
                [variant.color, variant.size].filter(Boolean).join(" "),
              )
              .filter(Boolean)
              .join(", ")
          : legacyVariants.trim(),
        attributes: attributes.filter(
          (attribute) => attribute.name.trim() && attribute.value.trim(),
        ),
        variantRows: variants,
        price,
        cost: cost.trim() ? Number(cost) : undefined,
        stock,
        status,
      }, initial);
      router.push("/seller/products");
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Не удалось сохранить товар.",
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <header className="mb-7 flex items-center gap-3">
        <Button asChild size="icon" variant="outline">
          <Link href="/seller/products" aria-label="К списку товаров">
            <ArrowLeft size={16} />
          </Link>
        </Button>
        <div>
          <p className="seller-eyebrow">Товары</p>
          <h1 className="mt-1 text-lg font-semibold text-primary">
            {product ? "Редактирование товара" : "Создание товара"}
          </h1>
        </div>
      </header>
      {product?.status === "rejected" && (
        <div
          role="status"
          className="mb-4 rounded-lg border border-destructive/30 bg-white p-4 text-sm"
        >
          <p className="font-medium text-destructive">
            Модератор отклонил товар
          </p>
          {product.rejectionReason && (
            <p className="mt-1 whitespace-pre-line break-words">
              Причина: {product.rejectionReason}
            </p>
          )}
          <p className="seller-muted mt-1">
            Исправьте карточку и снова отправьте её на модерацию.
          </p>
        </div>
      )}
      <form onSubmit={submit}>
        <div className="seller-product-layout">
          <div className="seller-product-panels">
            <Panel>
              <div className="seller-product-section">
                <h2>Основная информация</h2>
                <p>Общие данные о товаре</p>
                <div className="seller-product-general">
                  <div>
                    <div className="seller-photo-main">
                      {photos[selectedPhoto] ? (
                        <Image
                          src={photos[selectedPhoto]}
                          alt={name || "Фото товара"}
                          fill
                          unoptimized
                          className="object-contain"
                        />
                      ) : (
                        <ImageIcon
                          size={36}
                          className="text-muted-foreground"
                          aria-hidden="true"
                        />
                      )}
                    </div>
                    <div className="seller-photo-strip">
                      {photos.map((photo, index) => (
                        <div key={photo} className="seller-photo-small">
                          <button
                            type="button"
                            className="h-full w-full"
                            aria-label={"Выбрать фото " + (index + 1)}
                            aria-pressed={selectedPhoto === index}
                            onClick={() => setSelectedPhoto(index)}
                          >
                            <Image
                              src={photo}
                              width={50}
                              height={50}
                              alt=""
                              unoptimized
                            />
                          </button>
                          <button
                            type="button"
                            disabled={readingPhoto || saving}
                            aria-label={"Удалить фото " + (index + 1)}
                            className="absolute top-0 right-0 rounded bg-white/90 p-0.5"
                            onClick={() => removePhoto(index)}
                          >
                            <X size={12} />
                          </button>
                        </div>
                      ))}
                      {photos.length < 5 && (
                        <button
                          type="button"
                          className="seller-photo-small seller-photo-add"
                          aria-label="Добавить фото товара"
                          disabled={readingPhoto || saving}
                          onClick={() => fileInput.current?.click()}
                        >
                          <Plus size={17} />
                        </button>
                      )}
                    </div>
                    <input
                      ref={fileInput}
                      type="file"
                      multiple
                      accept="image/jpeg,image/png,image/webp"
                      onChange={changePhotos}
                      disabled={readingPhoto || saving}
                      className="sr-only"
                      aria-label="Фото товара"
                    />
                    {readingPhoto && (
                      <p role="status" className="seller-muted mt-2 text-xs">
                        Загрузка фото...
                      </p>
                    )}
                  </div>
                  <div className="seller-fields content-start gap-y-4">
                    <label className="seller-field">
                      Название *
                      <Input
                        required
                        maxLength={120}
                        value={name}
                        onChange={(event) => setName(event.target.value)}
                      />
                    </label>
                    <label className="seller-field">
                      Категория *
                      <SelectField
                        className="seller-select"
                        required
                        value={category}
                        onChange={(event) => setCategory(event.target.value)}
                      >
                        <option value="">Выберите категорию</option>
                        {categoryList.map((item) => (
                          <option key={item.id} value={item.name}>
                            {(item.parent ? item.parent + " / " : "") + item.name}
                          </option>
                        ))}
                      </SelectField>
                    </label>
                    <label className="seller-field seller-field-wide">
                      Бренд
                      <Input
                        maxLength={100}
                        value={brand}
                        onChange={(event) => setBrand(event.target.value)}
                      />
                    </label>
                    <div className="seller-field seller-field-wide">
                      <label htmlFor="product-description">Описание</label>
                      <Textarea
                        id="product-description"
                        value={description}
                        onChange={(event) => setDescription(event.target.value)}
                        maxLength={2000}
                        readOnly={writing}
                        className={writing ? "lucy-writing" : ""}
                      />
                      <button
                        type="button"
                        className="w-fit text-xs text-primary underline underline-offset-2"
                        disabled={aiPending}
                        onClick={() => proposeDescription("description")}
                      >
                        Сгенерировать описание
                      </button>
                      {status("description")}
                    </div>
                  </div>
                </div>
              </div>
            </Panel>
            <div className="seller-assistant-banner">
              <span className="seller-bot">
                <Bot size={22} />
              </span>
              <div className="flex-1">
                <h2>ИИ-генерация описания</h2>
                <p className="seller-muted mt-1">
                  Использует название и характеристики, которые вы указали
                </p>
                {status("banner")}
              </div>
              <Button
                type="button"
                variant="outline"
                disabled={aiPending}
                onClick={() => proposeDescription("banner")}
              >
                Улучшить текст
              </Button>
            </div>
            <Panel>
              <div className="seller-product-section" ref={attributesPanel}>
                <h2>Характеристики</h2>
                <p>
                  Параметры по выбранной категории. Заполните обязательные и
                  рекомендуемые поля
                </p>
                <div
                  className="seller-tabs"
                  role="group"
                  aria-label="Группы характеристик"
                >
                  {["Обязательные", "Рекомендуемые", "Дополнительные"].map(
                    (tab) => (
                      <Button
                        type="button"
                        key={tab}
                        variant={attributeTab === tab ? "default" : "ghost"}
                        aria-pressed={attributeTab === tab}
                        onClick={() => setAttributeTab(tab)}
                      >
                        {tab}
                      </Button>
                    ),
                  )}
                </div>
                {category === "Одежда" &&
                  (attributeTab === "Обязательные" || showAllAttributes) && (
                    <div className="seller-fields mb-4">
                      {clothingFields.map((field) => (
                        <label className="seller-field" key={field.name}>
                          {field.name}
                          <SelectField
                            className="seller-select"
                            value={attributeValue(field.name)}
                            onChange={(event) =>
                              setAttribute(field.name, event.target.value)
                            }
                          >
                            <option value="">Выберите</option>
                            {Array.from(
                              new Set(
                                [
                                  ...field.values,
                                  attributeValue(field.name),
                                ].filter(Boolean),
                              ),
                            ).map((value) => (
                              <option key={value}>{value}</option>
                            ))}
                          </SelectField>
                        </label>
                      ))}
                    </div>
                  )}
                <div className="grid gap-3">
                  {visibleAttributes.map((attribute) => {
                    const index = attributes.indexOf(attribute);
                    return (
                      <div key={index} className="flex items-end gap-3">
                        <label className="seller-field flex-1">
                          Название
                          <Input
                            value={attribute.name}
                            aria-label={
                              "Название характеристики " + (index + 1)
                            }
                            maxLength={100}
                            onChange={(event) =>
                              setAttributes((current) =>
                                current.map((item, position) =>
                                  position === index
                                    ? { ...item, name: event.target.value }
                                    : item,
                                ),
                              )
                            }
                          />
                        </label>
                        <label className="seller-field flex-1">
                          Значение
                          <Input
                            value={attribute.value}
                            placeholder="Впишите значение"
                            aria-label={
                              "Значение характеристики " + (index + 1)
                            }
                            maxLength={200}
                            onChange={(event) =>
                              setAttributes((current) =>
                                current.map((item, position) =>
                                  position === index
                                    ? { ...item, value: event.target.value }
                                    : item,
                                ),
                              )
                            }
                          />
                        </label>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          aria-label={
                            "Удалить характеристику " + attribute.name
                          }
                          onClick={() =>
                            setAttributes((current) =>
                              current.filter(
                                (_, position) => position !== index,
                              ),
                            )
                          }
                        >
                          <Trash2 size={15} />
                        </Button>
                      </div>
                    );
                  })}
                  {(attributeTab === "Дополнительные" || showAllAttributes) && (
                    <>
                      <label className="seller-field">
                        Дополнительные характеристики
                        <Textarea
                          name="details"
                          value={details}
                          onChange={(event) => setDetails(event.target.value)}
                          maxLength={1000}
                        />
                      </label>
                      <label className="seller-field">
                        Ключевые слова
                        <Input
                          name="tags"
                          value={tags}
                          onChange={(event) => setTags(event.target.value)}
                          maxLength={300}
                          placeholder="Через запятую"
                        />
                      </label>
                    </>
                  )}
                </div>
                {attributeTab !== "Дополнительные" && !showAllAttributes && (
                  <>
                    <input type="hidden" name="details" value={details} />
                    <input type="hidden" name="tags" value={tags} />
                  </>
                )}
                <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => setShowAllAttributes(!showAllAttributes)}
                  >
                    {showAllAttributes
                      ? "Свернуть характеристики"
                      : "Показать все характеристики"}
                    <ChevronDown size={16} />
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => {
                      const number = attributes.length + 1;
                      setAttributes((current) => [
                        ...current,
                        {
                          name: "Характеристика " + number,
                          value: "",
                          group: attributeTab,
                        },
                      ]);
                    }}
                  >
                    <Plus size={16} />
                    Добавить характеристику
                  </Button>
                </div>
              </div>
            </Panel>
            <Panel>
              <div className="seller-product-section">
                <h2>Варианты и комплектация</h2>
                <p>
                  Создайте модификации товара: цвет, размер, объём и другие
                  параметры
                </p>
                <div
                  className="seller-tabs"
                  role="group"
                  aria-label="Параметры вариантов"
                >
                  <Button
                    type="button"
                    variant={variantMode === "single" ? "default" : "outline"}
                    aria-pressed={variantMode === "single"}
                    onClick={() => setVariantMode("single")}
                  >
                    <ImageIcon size={15} />
                    Один параметр
                  </Button>
                  <Button
                    type="button"
                    variant={
                      variantMode === "combination" ? "default" : "outline"
                    }
                    aria-pressed={variantMode === "combination"}
                    onClick={() => setVariantMode("combination")}
                  >
                    <Grid2X2 size={15} />
                    Комбинация параметров
                  </Button>
                </div>
                {!variants.length && (
                  <div className="seller-fields">
                    <label className="seller-field">
                      Цена, ₽
                      <Input
                        name="price"
                        type="number"
                        min={0}
                        max={100000000}
                        step="0.01"
                        required
                        value={basePrice}
                        onChange={(event) => setBasePrice(event.target.value)}
                      />
                    </label>
                    <label className="seller-field">
                      Остаток
                      <Input
                        name="stock"
                        type="number"
                        min={0}
                        max={1000000}
                        step={1}
                        required
                        value={baseStock}
                        onChange={(event) => setBaseStock(event.target.value)}
                      />
                    </label>
                    <label className="seller-field">
                      Артикул
                      <Input
                        name="sku"
                        value={sku}
                        onChange={(event) => setSku(event.target.value)}
                        maxLength={100}
                      />
                    </label>
                    <label className="seller-field">
                      Варианты
                      <Input
                        name="legacyVariants"
                        value={legacyVariants}
                        onChange={(event) =>
                          setLegacyVariants(event.target.value)
                        }
                        maxLength={300}
                        placeholder="Через запятую"
                      />
                    </label>
                  </div>
                )}
                <div className="seller-fields mt-4">
                  <label className="seller-field">
                    Себестоимость, ₽
                    <Input
                      name="cost"
                      type="number"
                      min={0}
                      max={100000000}
                      step="0.01"
                      value={cost}
                      onChange={(event) => setCost(event.target.value)}
                      placeholder="Необязательно"
                    />
                    <small className="seller-muted font-normal">
                      Видна только вам. Нужна, чтобы считать прибыль.
                    </small>
                  </label>
                </div>
                {variants.length > 0 && (
                  <>
                    <input type="hidden" name="sku" value={sku} />
                    <input
                      type="hidden"
                      name="legacyVariants"
                      value={legacyVariants}
                    />
                  </>
                )}
              </div>
              {variants.length > 0 && (
                <div className="seller-table-scroll">
                  <table className="seller-table">
                    <thead>
                      <tr>
                        <th scope="col">
                          <input
                            type="checkbox"
                            aria-label="Выбрать все варианты"
                            checked={
                              selectedVariants.length === variants.length
                            }
                            onChange={(event) =>
                              setSelectedVariants(
                                event.target.checked
                                  ? variants.map((variant) => variant.id)
                                  : [],
                              )
                            }
                          />
                        </th>
                        <th scope="col">Фото</th>
                        <th scope="col">Цвет</th>
                        {variantMode === "combination" && (
                          <th scope="col">Размер</th>
                        )}
                        <th scope="col">Артикул</th>
                        <th scope="col">Цена, ₽</th>
                        <th scope="col">Остаток</th>
                        <th scope="col">
                          <span className="sr-only">Действия</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {variants.map((variant, index) => (
                        <tr key={variant.id}>
                          <td>
                            <input
                              type="checkbox"
                              aria-label={"Выбрать вариант " + (index + 1)}
                              checked={selectedVariants.includes(variant.id)}
                              onChange={(event) =>
                                setSelectedVariants((current) =>
                                  event.target.checked
                                    ? [...current, variant.id]
                                    : current.filter((id) => id !== variant.id),
                                )
                              }
                            />
                          </td>
                          <td>
                            {photos[0] ? (
                              <Image
                                src={photos[0]}
                                alt=""
                                width={32}
                                height={32}
                                unoptimized
                                className="h-8 w-8 rounded object-contain"
                              />
                            ) : (
                              <ImageIcon size={22} className="text-primary" />
                            )}
                          </td>
                          <td>
                            <Input
                              aria-label={"Цвет варианта " + (index + 1)}
                              className="min-w-24"
                              value={variant.color}
                              maxLength={50}
                              onChange={(event) =>
                                changeVariant(variant.id, {
                                  color: event.target.value,
                                })
                              }
                            />
                          </td>
                          {variantMode === "combination" && (
                            <td>
                              <Input
                                aria-label={"Размер варианта " + (index + 1)}
                                className="min-w-20"
                                value={variant.size}
                                maxLength={30}
                                onChange={(event) =>
                                  changeVariant(variant.id, {
                                    size: event.target.value,
                                  })
                                }
                              />
                            </td>
                          )}
                          <td>
                            <Input
                              aria-label={"Артикул варианта " + (index + 1)}
                              className="min-w-24"
                              value={variant.sku}
                              maxLength={100}
                              onChange={(event) =>
                                changeVariant(variant.id, {
                                  sku: event.target.value,
                                })
                              }
                            />
                          </td>
                          <td>
                            <Input
                              aria-label={"Цена варианта " + (index + 1)}
                              className="min-w-24"
                              required
                              type="number"
                              min={0}
                              max={100000000}
                              step="0.01"
                              value={variant.price}
                              onChange={(event) =>
                                changeVariant(variant.id, {
                                  price: Number(event.target.value),
                                })
                              }
                            />
                          </td>
                          <td>
                            <Input
                              aria-label={"Остаток варианта " + (index + 1)}
                              className="min-w-20"
                              required
                              type="number"
                              min={0}
                              max={1000000}
                              step={1}
                              value={variant.stock}
                              onChange={(event) =>
                                changeVariant(variant.id, {
                                  stock: Number(event.target.value),
                                })
                              }
                            />
                          </td>
                          <td>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-sm"
                              aria-label={"Удалить вариант " + (index + 1)}
                              onClick={() => {
                                setVariants((current) =>
                                  current.filter(
                                    (item) => item.id !== variant.id,
                                  ),
                                );
                                setSelectedVariants((current) =>
                                  current.filter((id) => id !== variant.id),
                                );
                              }}
                            >
                              <Trash2 size={16} />
                            </Button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              <div className="flex flex-wrap gap-2 p-4">
                <Button type="button" variant="outline" onClick={addVariant}>
                  <Plus size={16} />
                  Добавить вариант
                </Button>
                {selectedVariants.length > 0 && (
                  <Button
                    type="button"
                    variant="destructive"
                    onClick={() => {
                      setVariants((current) =>
                        current.filter(
                          (variant) => !selectedVariants.includes(variant.id),
                        ),
                      );
                      setSelectedVariants([]);
                    }}
                  >
                    Удалить выбранные
                  </Button>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  onClick={proposePrice}
                  disabled={aiPending}
                >
                  Подсказать цену
                </Button>
                {status("price")}
                {priceSuggestion && (
                  <p role="status" className="seller-muted self-center text-xs">
                    {priceSuggestion}
                  </p>
                )}
              </div>
            </Panel>
          </div>
          <aside className="seller-product-aside">
            <Panel>
              <div className="seller-panel-body">
                <h2>Проверка карточки</h2>
                <p className="my-2 text-primary">
                  <strong className="text-2xl font-normal">{score}</strong>
                  <span className="seller-muted">/100</span>
                </p>
                <progress
                  className="h-1.5 w-full accent-emerald-700"
                  value={score}
                  max={100}
                  aria-label="Заполнение карточки"
                />
                <div className="seller-checklist">
                  {checks.map((check) => (
                    <p key={check.label} className="flex items-center gap-2">
                      <span
                        className={
                          "grid size-4 place-items-center rounded border " +
                          (check.done ? "bg-primary text-white" : "")
                        }
                      >
                        {check.done && <Check size={12} />}
                      </span>
                      {check.label}
                    </p>
                  ))}
                </div>
                <div className="grid gap-2">
                  <Button type="button" disabled={aiPending} onClick={checkQuality}>
                    <Sparkles size={16} />
                    Проверить качество
                  </Button>
                </div>
                {status("quality")}
                {advice && (
                  <div className="lucy-advice">
                    {advice.tips.length > 0 && (
                      <>
                        <h3>Люся советует</h3>
                        <ol>
                          {advice.tips.map((tip) => (
                            <li key={tip}>{tip}</li>
                          ))}
                        </ol>
                      </>
                    )}
                    {!category && advice.category && (
                      <p>Категория: {advice.category}</p>
                    )}
                    {advice.attributes.length > 0 && (
                      <p>
                        Характеристики:{" "}
                        {advice.attributes.map((item) => item.name).join(", ")}
                      </p>
                    )}
                    {advice.keywords.length > 0 && (
                      <p>Ключевые слова: {advice.keywords.join(", ")}</p>
                    )}
                    <Button
                      type="button"
                      variant="outline"
                      className="px-1 text-[12px]"
                      disabled={aiPending}
                      onClick={applyRecommendation}
                    >
                      Применить рекомендацию
                    </Button>
                  </div>
                )}
              </div>
            </Panel>
            <Panel>
              <div className="seller-panel-body">
                <span className="seller-bot mb-3">
                  <Bot size={24} />
                </span>
                <h2 className="font-semibold">Помощь от Люси</h2>
                <p className="seller-muted mt-1 text-xs">
                  Могу предложить характеристики, описание и ключевые слова по
                  вашему товару
                </p>
                <div className="mt-4 grid gap-2">
                  <Button
                    type="button"
                    variant="secondary"
                    className="px-1 text-[13px]"
                    disabled={aiPending}
                    onClick={pickAttributes}
                  >
                    Подобрать характеристики
                  </Button>
                  <Button
                    type="button"
                    variant="secondary"
                    className="px-1 text-[13px]"
                    disabled={aiPending}
                    onClick={fillPhoto}
                  >
                    Заполнить по фото
                  </Button>
                </div>
                {status("help")}
              </div>
            </Panel>
          </aside>
        </div>
        {error && (
          <p role="alert" className="mt-4 text-destructive">
            {error}
          </p>
        )}
        {product?.status === "published" && (
          <p className="mt-4 text-sm text-muted-foreground">
            Если изменить название, описание или фото, товар снова уйдёт на
            модерацию и до одобрения пропадёт из каталога. Цена и остаток
            обновятся сразу.
          </p>
        )}
        <div className="seller-form-actions">
          <Button
            type="submit"
            value={product?.status === "published" ? "published" : "pending"}
            disabled={readingPhoto || saving}
          >
            {product?.status === "published"
              ? "Сохранить"
              : "Отправить на модерацию"}
          </Button>
          <Button
            type="submit"
            value="draft"
            variant="outline"
            disabled={readingPhoto || saving}
          >
            Сохранить черновик
          </Button>
          <Button asChild variant="outline">
            <Link href="/seller/products">Отменить</Link>
          </Button>
        </div>
      </form>
    </>
  );
}

export function EditProduct({ id }: { id: string }) {
  const { products, ready } = useMarket();
  const product = products.find((item) => item.id === id);
  if (!ready)
    return (
      <p role="status" className="seller-muted">
        Загрузка товара…
      </p>
    );
  if (product) return <ProductForm key={id} product={product} />;
  return (
    <div className="space-y-3">
      <h1 className="text-xl font-semibold">Товар не найден</h1>
      <Link href="/seller/products" className="text-primary underline">
        К списку товаров
      </Link>
    </div>
  );
}
