# -*- coding: utf-8 -*-
"""招商银行交易流水 PDF -> CSV / XLSX 转换专用脚本。

用法：
    python cmb_statement_pdf_to_table.py <pdf路径> [输出目录]

说明：
    - 依赖 pdfplumber（pip install pdfplumber）。
    - 针对招行电子版流水版式（竖版 595x842，单一 9.8pt 字号）。
    - 列边界基于实测：记账日期 36 / 货币 98.7 / 交易金额 156.3 /
      联机余额 234.7 / 交易摘要 307.9 / 对手信息 417.6。
    - 「对手信息」列户名过长时会折行到下一行，脚本会向下吸附合并。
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
    ("记账日期", 30, 95),
    ("货币", 95, 150),
    ("交易金额", 150, 230),
    ("联机余额", 230, 300),
    ("交易摘要", 300, 415),
    ("对手信息", 415, 560),
]

DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")


def extract_lines(page):
    """按 y 聚成行，返回 [(top, [col...])]。"""
    chars = [c for c in page.chars if round(c["size"], 1) == 9.8]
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
    """紧凑版：把折行（仅对手信息非空的行）按“最近距离”归并到主行。
    招行版式：同一笔交易，户名折行在主行上方约 6pt，账号折行在主行下方约 6pt；
    主行之间间距 20~27pt。因此取距离最近的主行归并，可避免错并相邻交易。
    """
    mains = []   # 主行 [(top, row)]
    wraps = []   # 折行 [(top, 对手文本)]
    with pdfplumber.open(pdf_path) as pdf:
        for page in pdf.pages:
            rows = extract_lines(page)
            started = False
            for top, row in rows:
                if not started:
                    if row[0] == "记账日期" or "Date" in row[0]:
                        started = True
                    continue
                if re.match(r"^\d+/\d+$", row[0]):
                    continue
                is_record = bool(DATE_RE.match(row[0]) and row[1] == "CNY"
                                 and re.match(r"^-?[\d,]+\.\d{2}$", row[2]))
                is_wrap = (not row[0]) and (not row[1]) and (not row[2]) and bool(row[5])
                if is_record:
                    mains.append((top, row))
                elif is_wrap:
                    wraps.append((top, row[5]))

    # 每个折行找距离最近的主行
    buckets = [[] for _ in mains]
    for wtop, wtext in wraps:
        nearest = min(range(len(mains)), key=lambda i: abs(mains[i][0] - wtop))
        buckets[nearest].append((wtop, wtext))

    # 组装：主行上方折行在前，主行本身对手列居中，下方折行在后
    all_data = []
    for i, (mtop, row) in enumerate(mains):
        above = sorted([t for t in buckets[i] if t[0] < mtop], key=lambda x: x[0])
        below = sorted([t for t in buckets[i] if t[0] >= mtop], key=lambda x: x[0])
        parts = [t[1] for t in above] + ([row[5]] if row[5] else []) + [t[1] for t in below]
        # 相邻两段：若前一段以非数字结尾、后一段以非数字开头（被拆开的中文词），直接相连不加空格
        merged = ""
        for seg in parts:
            if not merged:
                merged = seg
            elif re.search(r"[0-9A-Za-z]$", merged) and re.match(r"^[0-9A-Za-z]", seg):
                merged += seg  # 数字/字母相邻（账号拆分），相连
            elif re.search(r"[一-鿿]$", merged) and re.match(r"^[一-鿿]", seg):
                merged += seg  # 中文相邻（被拆开的词），相连
            else:
                merged += " " + seg
        row[5] = merged.strip()
        all_data.append(row)
    return all_data


def write_csv(all_data, csv_path):
    with open(csv_path, "w", newline="", encoding="utf-8-sig") as f:
        w = csv.writer(f)
        w.writerow([b[0] for b in BOUNDS])
        w.writerows(all_data)


def write_xlsx(all_data, xlsx_path):
    """用标准库 zipfile 写最小 xlsx，无需 openpyxl。"""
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
                    '<sheets><sheet name="交易流水" sheetId="1" r:id="rId1"/></sheets></workbook>')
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
        sys.exit("未解析到任何交易记录，请确认 PDF 版式是否与招行流水一致")

    csv_path = os.path.join(out_dir, base + ".csv")
    xlsx_path = os.path.join(out_dir, base + ".xlsx")
    write_csv(all_data, csv_path)
    write_xlsx(all_data, xlsx_path)
    print(f"交易记录: {len(all_data)} 行")
    print(f"CSV:  {csv_path}")
    print(f"XLSX: {xlsx_path}")


if __name__ == "__main__":
    main(sys.argv)
