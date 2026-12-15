package excel

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestOpenRowsScanDecode(t *testing.T) {
	path := createWorkbook(t)
	wb, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer closeWorkbook(t, wb)

	if got := wb.Sheets(); !slices.Equal(got, []string{"Sheet1"}) {
		t.Fatalf("Sheets() = %v", got)
	}

	rows, err := wb.Sheet("Sheet1").Rows()
	if err != nil {
		t.Fatalf("Rows() error = %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("Rows() len = %d", len(rows))
	}

	var seen []int
	if err := wb.Sheet("Sheet1").Scan(func(index int, row []string) error {
		seen = append(seen, index)
		return nil
	}); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if !slices.Equal(seen, []int{1, 2}) {
		t.Fatalf("Scan indexes = %v", seen)
	}

	people, err := Decode[Person](wb.Sheet("Sheet1"))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if len(people) != 2 || people[0].Name != "alice" || people[1].Age != 40 {
		t.Fatalf("Decode() = %+v", people)
	}

	type duplicateColumn struct {
		First  string `excel:"A"`
		Second string `excel:"a"`
	}
	if got, err := Decode[duplicateColumn](wb.Sheet("Sheet1")); got != nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Decode[duplicateColumn]() = %v, %v", got, err)
	}
	if got, err := Decode[Person](wb.Sheet("Sheet1")); err != nil || !slices.Equal(got, people) {
		t.Fatalf("Decode[Person]() after invalid tag = %v, %v", got, err)
	}
}

func TestOpenReaderAndInvalidInput(t *testing.T) {
	if _, err := OpenReader(nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("OpenReader(nil) = %v", err)
	}
	path := createWorkbook(t)
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("Open file: %v", err)
	}
	defer closeFile(t, file)

	wb, err := OpenReader(file)
	if err != nil {
		t.Fatalf("OpenReader() error = %v", err)
	}
	defer closeWorkbook(t, wb)

	if err := wb.Sheet("Sheet1").Scan(nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Scan(nil) error = %v", err)
	}
}

func TestNilWorkbookAndSheet(t *testing.T) {
	var wb *Workbook
	if err := wb.Close(); err != nil {
		t.Fatalf("nil Close() error = %v", err)
	}
	if got := wb.Sheets(); got != nil {
		t.Fatalf("nil Sheets() = %v", got)
	}
	if _, err := wb.Sheet("Sheet1").Rows(); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil Rows() error = %v", err)
	}

	var sheet *Sheet
	if _, err := sheet.Rows(); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil sheet Rows() error = %v", err)
	}
	if err := sheet.Scan(func(int, []string) error { return nil }); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil sheet Scan() error = %v", err)
	}
}

func TestOpenMissingFileAndBadWorkbook(t *testing.T) {
	if wb, err := Open(filepath.Join(t.TempDir(), "missing.xlsx")); wb != nil || err == nil {
		t.Fatalf("Open(missing) = %v, %v", wb, err)
	}
	if wb, err := OpenReader(strings.NewReader("not a workbook")); wb != nil || err == nil {
		t.Fatalf("OpenReader(bad) = %v, %v", wb, err)
	}
}

func TestTruncatedWorksheet(t *testing.T) {
	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	f.Sheet.Delete("xl/worksheets/sheet1.xml")
	f.Pkg.Store("xl/worksheets/sheet1.xml", []byte(`<worksheet><sheetData><row r="1"><c r="A1"><v>1</v></c></row>`))
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "truncated.xlsx")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = OpenReader(buf)
	if _, ok := errors.AsType[*xml.SyntaxError](err); !ok {
		t.Fatalf("OpenReader() error = %v", err)
	}
	_, err = Open(path)
	if _, ok := errors.AsType[*xml.SyntaxError](err); !ok {
		t.Fatalf("Open() error = %v", err)
	}
}

func TestRowsPreservesGaps(t *testing.T) {
	sheet := testSheet(t, map[string]string{"A2": "one", "A4": "two"})
	rows, err := sheet.Rows()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows, [][]string{{}, {"one"}, {}, {"two"}}) {
		t.Fatalf("Rows() = %#v", rows)
	}
}

func createWorkbook(t *testing.T) string {
	t.Helper()
	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	setCellValue(t, f, "A1", "alice")
	setCellValue(t, f, "B1", 30)
	setCellValue(t, f, "A2", "bob")
	setCellValue(t, f, "B2", 40)
	path := filepath.Join(t.TempDir(), "people.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("SaveAs() error = %v", err)
	}
	return path
}

func setCellValue(t testing.TB, f *excelize.File, cell string, value any) {
	t.Helper()
	if err := f.SetCellValue("Sheet1", cell, value); err != nil {
		t.Fatalf("SetCellValue(%q) error = %v", cell, err)
	}
}

func closeWorkbook(t testing.TB, wb *Workbook) {
	t.Helper()
	if err := wb.Close(); err != nil {
		t.Fatalf("Close workbook error = %v", err)
	}
}

func closeFile(t testing.TB, file *os.File) {
	t.Helper()
	if err := file.Close(); err != nil {
		t.Fatalf("Close file error = %v", err)
	}
}

func TestTrailingWorksheetData(t *testing.T) {
	for _, suffix := range []string{"<row", "<worksheet/>", "garbage", "<!-- valid -->\n"} {
		t.Run(suffix, func(t *testing.T) {
			f := excelize.NewFile()
			t.Cleanup(func() { _ = f.Close() })
			const part = "xl/worksheets/sheet1.xml"
			f.Sheet.Delete(part)
			f.Pkg.Store(part, []byte("<worksheet><sheetData/></worksheet>"+suffix))
			buf, err := f.WriteToBuffer()
			if err != nil {
				t.Fatal(err)
			}
			wb, err := OpenReader(buf)
			if wb != nil {
				defer closeWorkbook(t, wb)
			}
			if strings.HasPrefix(suffix, "<!--") {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if wb != nil || err == nil || !strings.Contains(err.Error(), `part="xl/worksheets/sheet1.xml"`) {
				t.Fatalf("OpenReader() returned workbook=%t, error=%v", wb != nil, err)
			}
		})
	}
}
