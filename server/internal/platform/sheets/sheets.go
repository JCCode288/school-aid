package sheets

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

type Column struct {
	Label   string
	Code    string
	Text    bool
	Choices []string
	Width   float64
}

type Sheet struct {
	Name     string
	Columns  []Column
	Rows     [][]any
	WithCode bool
}

func Write(s Sheet) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	name := s.Name
	if err := f.SetSheetName("Sheet1", name); err != nil {
		return nil, err
	}
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	text, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	first := 2
	if s.WithCode {
		first = 3
	}
	for i, c := range s.Columns {
		col, _ := excelize.ColumnNumberToName(i + 1)
		f.SetCellValue(name, col+"1", c.Label)
		f.SetCellStyle(name, col+"1", col+"1", bold)
		if s.WithCode {
			f.SetCellValue(name, col+"2", c.Code)
		}
		width := c.Width
		if width == 0 {
			width = 18
		}
		f.SetColWidth(name, col, col, width)
		last := first + len(s.Rows) + 200
		if c.Text {
			f.SetCellStyle(name, fmt.Sprintf("%s%d", col, first), fmt.Sprintf("%s%d", col, last), text)
		}
		if len(c.Choices) > 0 {
			dv := excelize.NewDataValidation(true)
			dv.Sqref = fmt.Sprintf("%s%d:%s%d", col, first, col, last)
			if err := dv.SetDropList(c.Choices); err != nil {
				return nil, err
			}
			if err := f.AddDataValidation(name, dv); err != nil {
				return nil, err
			}
		}
	}
	if s.WithCode {
		f.SetRowVisible(name, 2, false)
	}
	for r, row := range s.Rows {
		for i, v := range row {
			col, _ := excelize.ColumnNumberToName(i + 1)
			cell := fmt.Sprintf("%s%d", col, first+r)
			if s.Columns[i].Text {
				f.SetCellStr(name, cell, fmt.Sprint(v))
				continue
			}
			f.SetCellValue(name, cell, v)
		}
	}
	f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: first - 1, TopLeftCell: fmt.Sprintf("A%d", first), ActivePane: "bottomLeft"})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func FileName(parts ...string) string {
	r := strings.NewReplacer(" ", "-", "/", "-", "\\", "-")
	return r.Replace(strings.ToLower(strings.Join(parts, "-"))) + ".xlsx"
}
