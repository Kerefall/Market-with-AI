import assert from "node:assert/strict";
import { test } from "node:test";
import { deflateRawSync } from "node:zlib";
import { importTemplate, parseProducts } from "../src/lib/product-import.ts";

const categories = ["Посуда", "Декор для дома"];
const bytes = (text) => new TextEncoder().encode(text);

function zip(files) {
  const parts = [];
  const directory = [];
  let offset = 0;
  for (const [name, text] of Object.entries(files)) {
    const title = Buffer.from(name);
    const body = deflateRawSync(Buffer.from(text));
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(8, 8);
    local.writeUInt16LE(title.length, 26);
    const central = Buffer.alloc(46);
    central.writeUInt32LE(0x02014b50, 0);
    central.writeUInt16LE(8, 10);
    central.writeUInt32LE(body.length, 20);
    central.writeUInt16LE(title.length, 28);
    central.writeUInt32LE(offset, 42);
    parts.push(local, title, body);
    directory.push(central, title);
    offset += 30 + title.length + body.length;
  }
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(Object.keys(files).length, 10);
  end.writeUInt32LE(offset, 16);
  return new Uint8Array(Buffer.concat([...parts, ...directory, end]));
}

test("xlsx: общие строки, пропуски ячеек и строк", async () => {
  const strings = ["Название", "Категория", "Цена, ₽", "Остаток", "Кружка &amp; блюдце", "посуда"];
  const rows = await parseProducts(
    zip({
      "xl/sharedStrings.xml": "<sst>" + strings.map((s) => `<si><t>${s}</t></si>`).join("") + "</sst>",
      "xl/worksheets/sheet1.xml": `<worksheet><sheetData>
        <row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="D1" t="s"><v>2</v></c><c r="E1" t="s"><v>3</v></c></row>
        <row r="2"/>
        <row r="3"><c r="A3" t="s"><v>4</v></c><c r="B3" t="s"><v>5</v></c><c r="C3" s="1"/><c r="D3"><v>590.5</v></c><c r="E3"><v>7</v></c></row>
        <row r="4"><c r="A4" t="inlineStr"><is><t>Ваза</t></is></c><c r="B4" t="s"><v>5</v></c><c r="D4"><v>100</v></c><c r="E4"><v>1.5</v></c></row>
      </sheetData></worksheet>`,
    }),
    categories,
  );
  assert.deepEqual(
    rows.map((row) => [row.line, row.name, row.category, row.price, row.stock, row.error]),
    [
      [3, "Кружка & блюдце", "Посуда", 590.5, 7, ""],
      [4, "Ваза", "Посуда", 100, 1.5, "Проверьте остаток"],
    ],
  );
});

test("csv: образец читается обратно, кавычки и цены с пробелом", async () => {
  const [sample] = await parseProducts(bytes(importTemplate("Посуда")), categories);
  assert.equal(sample.error, "");
  assert.equal(sample.description, "Керамика, 350 мл");
  const rows = await parseProducts(
    bytes('Название;Категория;Цена;Остаток\r\n"Ваза ""Лён""";Декор для дома;1 200,50;3\r\nЛожка;Нет такой;10;1\r\n;Посуда;1;1\r\n'),
    categories,
  );
  assert.deepEqual(
    rows.map((row) => [row.name, row.price, row.error]),
    [
      ['Ваза "Лён"', 1200.5, ""],
      ["Ложка", 10, "Нет такой категории"],
      ["", 1, "Нет названия"],
    ],
  );
});

test("понятные ошибки", async () => {
  await assert.rejects(parseProducts(bytes("Имя;Цена\nа;1"), categories), /Название, Категория, Остаток/);
  await assert.rejects(parseProducts(bytes("Название;Категория;Цена;Остаток\n"), categories), /нет товаров/);
  await assert.rejects(parseProducts(new Uint8Array([0xd0, 0xcf, 0x11]), categories), /xlsx/);
});
