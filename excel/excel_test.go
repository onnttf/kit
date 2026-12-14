package excel

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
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

	if got := wb.Sheets(); !reflect.DeepEqual(got, []string{"Sheet1"}) {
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
	if !reflect.DeepEqual(seen, []int{1, 2}) {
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
	if got, err := Decode[Person](wb.Sheet("Sheet1")); err != nil || !reflect.DeepEqual(got, people) {
		t.Fatalf("Decode[Person]() after invalid tag = %v, %v", got, err)
	}
}

func TestOpenReaderAndInvalidInput(t *testing.T) {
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

func createWorkbook(t *testing.T) string {
	t.Helper()
	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	setCellValue(t, f, "A1", "alice")
	setCellValue(t, f, "B1", 30)
	setCellValue(t, f, "A2", "bob")
	setCellValue(t, f, "B2", 40)
	path := t.TempDir() + "/people.xlsx"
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
