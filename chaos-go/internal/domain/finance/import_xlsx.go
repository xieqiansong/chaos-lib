package finance

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

// parseXLSX 用标准库 zip+xml 读取最小 xlsx 结构，解析微信 xlsx 账单。
func parseXLSX(content []byte, source string) ([]ParsedRow, error) {
	zr, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}

	var shared []string
	if data, ok := importZipRead(zr, "xl/sharedStrings.xml"); ok {
		shared, err = importParseSharedStrings(data)
		if err != nil {
			return nil, err
		}
	}

	sheetName := "xl/worksheets/sheet1.xml"
	sheetData, ok := importZipRead(zr, sheetName)
	if !ok {
		for _, f := range zr.File {
			name := strings.TrimPrefix(f.Name, "/")
			if strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml") {
				sheetData, ok = importZipRead(zr, name)
				if ok {
					break
				}
			}
		}
	}
	if !ok {
		return nil, errors.New("无法识别 xlsx 文件（未找到工作表）")
	}

	grid, err := importParseSheetRows(sheetData, shared)
	if err != nil {
		return nil, err
	}

	// 银行流水的表头行不在 R1（有标题/卡号/合计前缀），且关键词与微信不同。
	// 先按 source 选表头定位策略，再路由到对应解析器。
	if SourceIsBank(source) {
		return parseBankXLSXGrid(source, grid)
	}

	headerIdx := -1
	for i, row := range grid {
		for _, cell := range row {
			if cell != "" && strings.Contains(cell, "交易时间") {
				headerIdx = i
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		return nil, errors.New("无法识别 xlsx 表头（未找到含'交易时间'的行）")
	}

	headerRow := grid[headerIdx]
	headers := make([]string, len(headerRow))
	for i, h := range headerRow {
		headers[i] = strings.TrimSpace(h)
	}
	return parseWechatRows(headers, grid[headerIdx+1:], source), nil
}

// parseBankXLSXGrid 银行流水 xlsx 的表头定位 + 解析：
// 在前 10 行内扫描特征列组合，命中即视为表头。
func parseBankXLSXGrid(source string, grid [][]string) ([]ParsedRow, error) {
	// 各银行的表头特征关键词（命中 2 个以上即视为表头行）
	var need []string
	switch source {
	case SourceICBC:
		need = []string{"交易日期", "收入/支出金额", "摘要"}
	case SourceCCB:
		need = []string{"交易日期", "交易金额", "摘要"}
	case SourceRCU:
		need = []string{"交易日期", "收支类型", "交易金额"}
	case SourceCMB:
		need = []string{"记账日期", "交易金额", "交易摘要"}
	case SourceCDRCB:
		need = []string{"交易日期", "借方金额", "贷方金额", "摘要"}
	}
	if len(need) == 0 {
		return nil, errors.New("无法识别银行流水格式")
	}

	headerIdx := -1
	limit := len(grid)
	if limit > 10 {
		limit = 10
	}
	for i := 0; i < limit; i++ {
		row := grid[i]
		hit := 0
		for _, cell := range row {
			cellTrim := strings.TrimSpace(cell)
			for _, kw := range need {
				if cellTrim == kw {
					hit++
					break
				}
			}
		}
		if hit >= 2 {
			headerIdx = i
			break
		}
	}
	if headerIdx < 0 {
		return nil, errors.New("无法识别银行流水表头（前 10 行未命中特征列）")
	}

	headerRow := grid[headerIdx]
	headers := make([]string, len(headerRow))
	for i, h := range headerRow {
		headers[i] = strings.TrimSpace(h)
	}
	rows := grid[headerIdx+1:]
	return parseBankRows(source, headers, rows), nil
}

func importZipRead(zr *zip.Reader, name string) ([]byte, bool) {
	for _, f := range zr.File {
		if strings.TrimPrefix(f.Name, "/") != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, false
		}
		return data, true
	}
	return nil, false
}

// importParseSharedStrings 解析 xl/sharedStrings.xml，每个 <si> 下所有 <t> 文本拼接为一项。
func importParseSharedStrings(data []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	var cur strings.Builder
	var inSI, inT bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "t":
				if inSI {
					inT = true
				}
			}
		case xml.CharData:
			if inSI && inT {
				cur.Write([]byte(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "si":
				out = append(out, cur.String())
				inSI = false
				inT = false
			}
		}
	}
	return out, nil
}

// importParseSheetRows 解析 worksheet，按 <c r="A1"> 列字母定位列索引，空单元格缺省。
func importParseSheetRows(data []byte, shared []string) ([][]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var rows [][]string
	var curRow []string
	var nextCol int
	var cellRef, cellType string
	var cellV, cellIS strings.Builder
	var inRow, inCell, inV, inIS, inT bool

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				inRow = true
				curRow = nil
				nextCol = 0
			case "c":
				if !inRow {
					continue
				}
				inCell = true
				cellRef, cellType = "", ""
				cellV.Reset()
				cellIS.Reset()
				inV, inIS, inT = false, false, false
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "r":
						cellRef = a.Value
					case "t":
						cellType = a.Value
					}
				}
			case "v":
				if inCell {
					inV = true
				}
			case "is":
				if inCell {
					inIS = true
				}
			case "t":
				if inCell && inIS {
					inT = true
				}
			}
		case xml.CharData:
			if inCell {
				if inV {
					cellV.Write([]byte(t))
				} else if inIS && inT {
					cellIS.Write([]byte(t))
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				inT = false
			case "is":
				inIS = false
				inT = false
			case "c":
				if !inCell {
					continue
				}
				val := importXLSXCellValue(cellType, cellV.String(), cellIS.String(), shared)
				idx := importXLSXColIndex(cellRef)
				if idx < 0 {
					idx = nextCol
				}
				curRow = importXLSXSetCell(curRow, idx, val)
				nextCol = idx + 1
				inCell = false
				inV, inIS, inT = false, false, false
			case "row":
				if len(curRow) > 0 {
					rows = append(rows, curRow)
				}
				inRow = false
				curRow = nil
			}
		}
	}
	return rows, nil
}

func importXLSXCellValue(cellType, rawV, rawIS string, shared []string) string {
	switch cellType {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(rawV))
		if err != nil || idx < 0 || idx >= len(shared) {
			return ""
		}
		return shared[idx]
	case "inlineStr":
		return rawIS
	case "str":
		return rawV
	case "b":
		if strings.TrimSpace(rawV) == "1" {
			return "TRUE"
		}
		return "FALSE"
	default:
		return rawV
	}
}

// importXLSXColIndex 将列字母（A、B、...、AA）转为 0 基列索引；无字母返回 -1。
func importXLSXColIndex(ref string) int {
	col, has := 0, false
	for _, r := range ref {
		switch {
		case r >= 'A' && r <= 'Z':
			col = col*26 + int(r-'A'+1)
			has = true
		case r >= 'a' && r <= 'z':
			col = col*26 + int(r-'a'+1)
			has = true
		default:
			if has {
				return col - 1
			}
			return -1
		}
	}
	if !has {
		return -1
	}
	return col - 1
}

func importXLSXSetCell(row []string, idx int, val string) []string {
	if idx < 0 {
		return row
	}
	if idx >= len(row) {
		padded := make([]string, idx+1)
		copy(padded, row)
		row = padded
	}
	if row[idx] == "" {
		row[idx] = val
	}
	return row
}
