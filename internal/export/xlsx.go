package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"

	"github.com/xuri/excelize/v2"
)

const (
	// XLSXName is the workbook that goes into Google Drive.
	XLSXName = "expenses.xlsx"

	sheetName = "Expenses"
)

// numericColumns are written as numbers, not text, so a spreadsheet can sum
// them. Everything else stays a string: ids, dates and slugs are identifiers.
var numericColumns = map[string]bool{
	"quantity":             true,
	"unit_price_cents":     true,
	"amount_cents":         true,
	"purchase_total_cents": true,
}

var columnWidths = map[string]float64{
	"date": 11, "month": 10, "account": 14, "origin": 13, "merchant": 20,
	"description": 44, "category": 14, "subcategory": 14, "item": 24,
	"quantity": 10, "unit": 8, "unit_price_cents": 16, "amount_cents": 14,
	"purchase_total_cents": 20, "currency": 9, "txn_id": 38, "expense_id": 38,
}

// XLSX turns the export's CSV into a workbook: one sheet, a frozen bold header,
// money and quantities as numbers, sensible widths.
func XLSX(data []byte) ([]byte, error) {
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	if len(records) < 2 {
		return nil, errors.New("export: no rows to write")
	}

	header := records[0]

	file := excelize.NewFile()
	defer file.Close()

	file.SetSheetName("Sheet1", sheetName)

	for i, name := range header {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := file.SetCellValue(sheetName, cell, name); err != nil {
			return nil, err
		}
	}

	bold, err := file.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	lastHeader, err := excelize.CoordinatesToCellName(len(header), 1)
	if err != nil {
		return nil, err
	}
	if err := file.SetCellStyle(sheetName, "A1", lastHeader, bold); err != nil {
		return nil, err
	}
	if err := file.SetPanes(sheetName, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
	}); err != nil {
		return nil, err
	}

	thousands, err := file.NewStyle(&excelize.Style{NumFmt: 3}) // #,##0
	if err != nil {
		return nil, err
	}

	for r, record := range records[1:] {
		for c, value := range record {
			cell, err := excelize.CoordinatesToCellName(c+1, r+2)
			if err != nil {
				return nil, err
			}
			if err := file.SetCellValue(sheetName, cell, value); err != nil {
				return nil, err
			}

			name := header[c]
			if !numericColumns[name] || value == "" {
				continue
			}
			if name == "quantity" {
				if number, err := strconv.ParseFloat(value, 64); err == nil {
					if err := file.SetCellValue(sheetName, cell, number); err != nil {
						return nil, err
					}
				}
				continue
			}
			if number, err := strconv.ParseInt(value, 10, 64); err == nil {
				if err := file.SetCellValue(sheetName, cell, number); err != nil {
					return nil, err
				}
				if err := file.SetCellStyle(sheetName, cell, cell, thousands); err != nil {
					return nil, err
				}
			}
		}
	}

	for i, name := range header {
		width, ok := columnWidths[name]
		if !ok {
			width = 14
		}
		column, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		if err := file.SetColWidth(sheetName, column, column, width); err != nil {
			return nil, err
		}
	}

	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}
