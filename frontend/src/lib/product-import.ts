// Чтение таблицы с товарами: .xlsx и .csv без сторонних библиотек.
export type ImportRow = {
  line: number;
  name: string;
  category: string;
  price: number;
  stock: number;
  sku: string;
  brand: string;
  description: string;
  error: string;
};
export const importColumns = [
  "Название",
  "Категория",
  "Цена",
  "Остаток",
  "Артикул",
  "Бренд",
  "Описание",
];
export const importLimit = 200;

async function unzip(data: Uint8Array) {
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let end = data.length - 22;
  while (end >= 0 && view.getUint32(end, true) !== 0x06054b50) end--;
  if (end < 0) throw new Error("Файл повреждён или это не таблица Excel.");
  const files = new Map<string, () => Promise<string>>();
  let at = view.getUint32(end + 16, true);
  for (let i = view.getUint16(end + 10, true); i > 0; i--) {
    const method = view.getUint16(at + 10, true);
    const size = view.getUint32(at + 20, true);
    const nameLength = view.getUint16(at + 28, true);
    const local = view.getUint32(at + 42, true);
    const name = new TextDecoder().decode(
      data.subarray(at + 46, at + 46 + nameLength),
    );
    files.set(name, async () => {
      const start =
        local + 30 + view.getUint16(local + 26, true) + view.getUint16(local + 28, true);
      const body = new Blob([data.slice(start, start + size)]);
      if (method === 0) return body.text();
      return new Response(
        body.stream().pipeThrough(new DecompressionStream("deflate-raw")),
      ).text();
    });
    at += 46 + nameLength + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return files;
}

function xmlText(xml: string) {
  // Фонетические подсказки (rPh) — не часть текста ячейки.
  const text = xml.replace(/<(?:\w+:)?rPh[\s\S]*?<\/(?:\w+:)?rPh>/g, "");
  return [...text.matchAll(/<(?:\w+:)?t(?:\s[^>]*)?>([\s\S]*?)<\/(?:\w+:)?t>/g)]
    .map((match) => decode(match[1]))
    .join("");
}
function decode(text: string) {
  return text
    .replace(/&#x([\da-f]+);/gi, (_, code) => String.fromCodePoint(parseInt(code, 16)))
    .replace(/&#(\d+);/g, (_, code) => String.fromCodePoint(Number(code)))
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&apos;/g, "'")
    .replace(/&amp;/g, "&");
}

async function readXlsx(data: Uint8Array): Promise<string[][]> {
  const files = await unzip(data);
  const sheet =
    files.get("xl/worksheets/sheet1.xml") ??
    [...files].find(([name]) => /^xl\/worksheets\/[^/]+\.xml$/.test(name))?.[1];
  if (!sheet) throw new Error("В файле нет листа с товарами.");
  const sharedXml = (await files.get("xl/sharedStrings.xml")?.()) ?? "";
  const shared = [
    ...sharedXml.matchAll(/<(?:\w+:)?si(?:\s[^>]*)?>([\s\S]*?)<\/(?:\w+:)?si>/g),
  ].map((match) => xmlText(match[1]));
  const rows: string[][] = [];
  for (const row of (await sheet()).matchAll(
    /<(?:\w+:)?row(\s[^>]*[^/])?>([\s\S]*?)<\/(?:\w+:)?row>/g,
  )) {
    const cells: string[] = [];
    for (const cell of row[2].matchAll(
      /<(?:\w+:)?c(\s[^>]*?)?(?:\/>|>([\s\S]*?)<\/(?:\w+:)?c>)/g,
    )) {
      const attributes = cell[1] ?? "";
      const letters = attributes.match(/\sr="([A-Z]+)/)?.[1];
      const column = letters
        ? [...letters].reduce((sum, ch) => sum * 26 + ch.charCodeAt(0) - 64, 0) - 1
        : cells.length;
      const type = attributes.match(/\st="(\w+)"/)?.[1];
      const body = cell[2] ?? "";
      const value = decode(body.match(/<(?:\w+:)?v[^>]*>([\s\S]*?)<\/(?:\w+:)?v>/)?.[1] ?? "");
      if (column > 100) continue;
      cells[column] =
        type === "s" ? (shared[Number(value)] ?? "") : type === "inlineStr" ? xmlText(body) : value;
    }
    // Пустые строки Excel пропускает: номер нужен, чтобы показать продавцу ту же строку, что в файле.
    const number = Number(row[1]?.match(/\sr="(\d+)"/)?.[1] ?? rows.length + 1);
    if (number > 10_000) break;
    rows[number - 1] = Array.from(cells, (value) => value ?? "");
  }
  return Array.from(rows, (row) => row ?? []);
}

function readCsv(data: Uint8Array): string[][] {
  let text: string;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(data);
  } catch {
    // Excel в русской Windows сохраняет CSV в этой кодировке.
    text = new TextDecoder("windows-1251").decode(data);
  }
  const first = text.split(/\r?\n/, 1)[0];
  const separator = [";", "\t", ","].find((item) => first.includes(item)) ?? ";";
  const rows: string[][] = [[]];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (quoted) {
      if (ch !== '"') cell += ch;
      else if (text[i + 1] === '"') {
        cell += ch;
        i++;
      } else quoted = false;
    } else if (ch === '"' && !cell) quoted = true;
    else if (ch === separator || ch === "\n") {
      rows[rows.length - 1].push(cell.replace(/\r$/, ""));
      cell = "";
      if (ch === "\n") rows.push([]);
    } else cell += ch;
  }
  rows[rows.length - 1].push(cell);
  return rows;
}

function number(value: string) {
  const clean = value.replace(/[\s\u00a0\u202f₽]/g, "").replace(",", ".");
  return clean === "" ? NaN : Number(clean);
}

export async function parseProducts(
  data: Uint8Array,
  categories: string[],
): Promise<ImportRow[]> {
  const zip = data[0] === 0x50 && data[1] === 0x4b;
  if (!zip && data[0] === 0xd0 && data[1] === 0xcf)
    throw new Error("Это старый формат .xls. Сохраните таблицу как .xlsx.");
  const rows = zip ? await readXlsx(data) : readCsv(data);
  const key = (value: string) => value.trim().toLocaleLowerCase("ru-RU");
  const header = (rows[0] ?? []).map((cell) => key(cell.split(",")[0]));
  const columns = importColumns.map((name) => header.indexOf(key(name)));
  const missing = importColumns.slice(0, 4).filter((_, i) => columns[i] < 0);
  if (missing.length)
    throw new Error("В первой строке нет столбцов: " + missing.join(", ") + ".");
  const result: ImportRow[] = [];
  rows.slice(1).forEach((cells, index) => {
    if (!cells.some((cell) => cell.trim())) return;
    const [name, category, price, stock, sku, brand, description] = columns.map(
      (column) => (cells[column] ?? "").trim(),
    );
    const found = categories.find((item) => key(item) === key(category));
    const row = {
      line: index + 2,
      name,
      category: found ?? category,
      price: number(price),
      stock: number(stock),
      sku,
      brand,
      description,
      error: "",
    };
    if (!name) row.error = "Нет названия";
    else if (!found) row.error = category ? "Нет такой категории" : "Не указана категория";
    else if (!(row.price > 0 && row.price <= 100_000_000)) row.error = "Проверьте цену";
    else if (!(Number.isInteger(row.stock) && row.stock >= 0 && row.stock <= 1_000_000))
      row.error = "Проверьте остаток";
    result.push(row);
  });
  if (!result.length) throw new Error("В таблице нет товаров.");
  if (result.length > importLimit)
    throw new Error("За один раз можно загрузить до " + importLimit + " товаров.");
  return result;
}

export function importTemplate(category: string) {
  const cell = (value: string) => '"' + value.replace(/"/g, '""') + '"';
  return (
    "\ufeff" +
    [
      importColumns,
      ["Кружка синяя", category, "590", "20", "KR-01", "Дом", "Керамика, 350 мл"],
    ]
      .map((row) => row.map(cell).join(";"))
      .join("\r\n")
  );
}
