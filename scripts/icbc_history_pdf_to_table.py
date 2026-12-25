# -*- coding: utf-8 -*-
"""工商银行借记账户历史明细 PDF -> CSV / XLSX 转换专用脚本。

用法：
    python icbc_history_pdf_to_table.py <pdf路径> [输出目录]

说明：
    - 依赖 pdfplumber（pip install pdfplumber）。
    - XLSX 用标准库 zipfile 直接生成，无需 openpyxl。
    - 针对工行历史明细电子版版式：正文 7.0pt、对方户名 2.9pt 微缩、
      "（空）" 6.5pt、叠加 22pt 旋转二维码防伪水印。
    - 列边界基于 842x595 横版实测，版式若变需校准 BOUNDS。
"""
import csv
import os
import re
import sys

try:
    import pdfplumber
except ImportError:
    sys.exit("缺少依赖，请先执行：pip install pdfplumber")

# 列边界（基于第 1 页实测 x 坐标，横版 842x595）
BOUNDS = [
    ("交易日期", 80, 135),
    ("账号", 135, 215),
    ("储种", 215, 245),
    ("序号", 245, 275),
    ("币种", 275, 310),
    ("钞汇", 310, 340),
    ("摘要", 340, 378),
    ("地区", 378, 435),
    ("收入/支出金额", 435, 520),
    ("余额", 520, 580),
    ("对方户名", 580, 650),
    ("对方账号", 650, 715),
    ("渠道", 715, 780),
]


def extract_rows(page):
    """返回 [(y, [col_str1, ...])]。
    主体取 7.0pt 字符；对方户名列叠加 2.9pt（微缩户名）与 6.5pt（（空））字符。
    """
    main = [c for c in page.chars if round(c["size"], 1) == 7.0 and c["x0"] < 760]
    extra = [c for c in page.chars
             if round(c["size"], 1) in (2.9, 6.5) and 560 <= c["x0"] < 655]
    chars = main + extra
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


def is_date(s):
    return bool(re.match(r"^\d{4}-\d{2}-\d{2}$", s.strip()))


def parse_pdf(pdf_path):
    """解析整本 PDF，返回交易记录二维列表。"""
    all_data = []
    with pdfplumber.open(pdf_path) as pdf:
        for page in pdf.pages:
            rows = extract_rows(page)
            started = False
            i = 0
            while i < len(rows):
                top, row = rows[i]
                if not started:
                    if row[0] == "交易日期":
                        started = True
                    i += 1
                    continue
                # 数据行：账号为 15~19 位数字（剔除合计行/页码行）
                if row[1] and re.match(r"^\d{15,19}$", row[1].strip()):
                    date_str = ""
                    for j in range(i - 1, max(i - 4, -1), -1):
                        cand = rows[j][1][0].strip()
                        if is_date(cand):
                            date_str = cand
                            break
                    for j in range(i + 1, min(i + 4, len(rows))):
                        cand = rows[j][1][0].strip()
                        if re.match(r"^\d{2}:\d{2}:\d{2}$", cand):
                            date_str = date_str + " " + cand
                            break
                    row[0] = date_str.strip()
                    if row[10] == "":
                        row[10] = "（空）"
                    all_data.append(row)
                i += 1
    return all_data


def write_csv(all_data, csv_path):
    with open(csv_path, "w", newline="", encoding="utf-8-sig") as f:
        w = csv.writer(f)
        w.writerow([b[0] for b in BOUNDS])
        w.writerows(all_data)


def write_xlsx(all_data, xlsx_path):
    """用标准库 zipfile 写最小 xlsx（共享字符串表），无需 openpyxl。"""
    import zipfile
    from xml.sax.saxutils import escape

    header = [b[0] for b in BOUNDS]
    all_rows = [header] + all_data
    strs = []
    idx = {}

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
                    '<sheets><sheet name="历史明细" sheetId="1" r:id="rId1"/></sheets></workbook>')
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
        sys.exit("未解析到任何交易记录，请确认 PDF 版式是否与工行历史明细一致")

    csv_path = os.path.join(out_dir, base + ".csv")
    xlsx_path = os.path.join(out_dir, base + ".xlsx")
    write_csv(all_data, csv_path)
    write_xlsx(all_data, xlsx_path)
    print(f"交易记录: {len(all_data)} 行")
    print(f"CSV:  {csv_path}")
    print(f"XLSX: {xlsx_path}")


if __name__ == "__main__":
    main(sys.argv)
