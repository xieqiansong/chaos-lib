# -*- coding: utf-8 -*-
"""成都农村商业银行客户明细 PDF -> CSV / XLSX 转换专用脚本。

用法：
    python cdrcb_statement_pdf_to_table.py <pdf路径> [输出目录]

说明：
    - 依赖 pdfplumber（pip install pdfplumber）。
    - 针对成都农商行电子版「客户明细」版式（横版 842x595，9pt 正文）。
    - 列边界基于实测：序号 31 / 子序号 52 / 交易日期 102 / 摘要 140 /
      币种 225 / 借方金额 250 / 贷方金额 305 / 余额 365 / 附言 440 /
      对方账号 520 / 对方户名 655。
    - 交易日期由 YYYYMMDD 转为 YYYY-MM-DD。
"""
import csv
import os
import re
import sys

try:
    import pdfplumber
except ImportError:
    sys.exit("缺少依赖，请先执行：pip install pdfplumber")

BOUNDS = [
    ("序号", 28, 52),
    ("子序号", 52, 100),
    ("交易日期", 100, 140),
    ("摘要", 140, 225),
    ("币种", 225, 250),
    ("借方金额", 250, 305),
    ("贷方金额", 305, 365),
    ("余额", 365, 440),
    ("附言", 440, 520),
    ("对方账号", 520, 655),
    ("对方户名", 655, 842),
]


def extract_lines(page):
    chars = [c for c in page.chars if round(c["size"], 1) == 9.0]
    chars.sort(key=lambda c: (c["top"], c["x0"]))
    lines = []
    for c in chars:
        if lines and abs(c["top"] - lines[-1][0]) <= 3.0:
            lines[-1][1].append(c)
        else:
            lines.append((c["top"], [c]))
    rows = []
    for top, chs in lines:
        row = []
        for name, lo, hi in BOUNDS:
            cell = "".join(c["text"] for c in sorted(
                [x for x in chs if lo <= (x["x0"] + x["x1"]) / 2 < hi],
                key=lambda x: x["x0"]))
            row.append(cell.strip())
        rows.append((top, row))
    return rows


def parse_pdf(pdf_path):
    all_data = []
    with pdfplumber.open(pdf_path) as pdf:
        for page in pdf.pages:
            rows = extract_lines(page)
            started = False
            for top, row in rows:
                if not started:
                    if row[0] == "序号" and row[2] == "交易日期":
                        started = True
                    continue
                # 数据行：交易日期为 8 位数字 YYYYMMDD
                if not re.match(r"^\d{8}$", row[2]):
                    continue
                # 日期格式化 20241221 -> 2024-12-21
                d = row[2]
                row[2] = f"{d[0:4]}-{d[4:6]}-{d[6:8]}"
                all_data.append(row)
    return all_data


def write_csv(all_data, csv_path):
    with open(csv_path, "w", newline="", encoding="utf-8-sig") as f:
        w = csv.writer(f)
        w.writerow([b[0] for b in BOUNDS])
        w.writerows(all_data)


def write_xlsx(all_data, xlsx_path):
    import zipfile
    from xml.sax.saxutils import escape

    header = [b[0] for b in BOUNDS]
    all_rows = [header] + all_data
    strs, idx = [], {}

    def si(s):
        if s not in idx:
            idx[s] = len(strs)
            strs.append(s)
        return idx[s]

    body_rows = []
    for rn, r in enumerate(all_rows, start=1):
        cells = []
        for ci, val in enumerate(r):
            col = chr(ord("A") + ci)
            cells.append(f'<c r="{col}{rn}" t="s"><v>{si(val)}</v></c>')
        body_rows.append(f"<row>{''.join(cells)}</row>")

    sheet_xml = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                 '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
                 f"<sheetData>{''.join(body_rows)}</sheetData></worksheet>")
    ss_xml = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
              '<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
              f'count="{sum(len(r) for r in all_rows)}" uniqueCount="{len(strs)}">'
              + "".join(f"<si><t>{escape(s)}</t></si>" for s in strs) + "</sst>")
    workbook_xml = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                    '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
                    'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
                    '<sheets><sheet name="客户明细" sheetId="1" r:id="rId1"/></sheets></workbook>')
    wb_rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
               '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
               '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>'
               '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>'
               '</Relationships>')
    root_rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                 '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                 '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>'
                 '</Relationships>')
    content_types = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                     '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                     '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
                     '<Default Extension="xml" ContentType="application/xml"/>'
                     '<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>'
                     '<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
                     '<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>'
                     '</Types>')

    with zipfile.ZipFile(xlsx_path, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("[Content_Types].xml", content_types)
        z.writestr("_rels/.rels", root_rels)
        z.writestr("xl/workbook.xml", workbook_xml)
        z.writestr("xl/_rels/workbook.xml.rels", wb_rels)
        z.writestr("xl/worksheets/sheet1.xml", sheet_xml)
        z.writestr("xl/sharedStrings.xml", ss_xml)


def main(argv):
    if len(argv) < 2:
        sys.exit(__doc__)
    pdf_path = argv[1]
    if not os.path.isfile(pdf_path):
        sys.exit(f"文件不存在: {pdf_path}")
    out_dir = argv[2] if len(argv) > 2 else os.path.dirname(pdf_path)
    os.makedirs(out_dir, exist_ok=True)
    base = os.path.splitext(os.path.basename(pdf_path))[0]

    all_data = parse_pdf(pdf_path)
    if not all_data:
        sys.exit("未解析到任何交易记录，请确认 PDF 版式是否与成都农商行客户明细一致")

    csv_path = os.path.join(out_dir, base + ".csv")
    xlsx_path = os.path.join(out_dir, base + ".xlsx")
    write_csv(all_data, csv_path)
    write_xlsx(all_data, xlsx_path)
    print(f"交易记录: {len(all_data)} 行")
    print(f"CSV:  {csv_path}")
    print(f"XLSX: {xlsx_path}")


if __name__ == "__main__":
    main(sys.argv)
