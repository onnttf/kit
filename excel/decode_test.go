package excel

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

type Person struct {
	Name string `excel:"A"`
	Age  int    `excel:"B"`
}

func TestDecodeRejectsOverflowingColumnTag(t *testing.T) {
	type overflowColumn struct {
		Name string `excel:"ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ"`
	}
	path := createWorkbook(t)
	if got, err := Read[overflowColumn](path, "Sheet1"); got != nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Read[overflowColumn]() = %v, %v; want ErrInvalidInput", got, err)
	}
	if got, err := Read[Person](path, "Sheet1"); err != nil || len(got) != 2 || got[0].Name != "alice" {
		t.Fatalf("Read[Person]() after invalid tag = %v, %v", got, err)
	}
}

func TestReadAndDecodeError(t *testing.T) {
	path := createWorkbook(t)
	people, err := Read[Person](path, "Sheet1")
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(people) != 2 {
		t.Fatalf("Read() len = %d", len(people))
	}

	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	setCellValue(t, f, "A1", "alice")
	setCellValue(t, f, "B1", 30)
	setCellValue(t, f, "A2", "bob")
	setCellValue(t, f, "B2", "not-int")
	bad := filepath.Join(t.TempDir(), "bad.xlsx")
	if err := f.SaveAs(bad); err != nil {
		t.Fatalf("SaveAs() error = %v", err)
	}
	got, err := Read[Person](bad, "Sheet1")
	_, ok := errors.AsType[*strconv.NumError](err)
	if got != nil || !errors.Is(err, ErrDecode) || !ok {
		t.Fatalf("Read(bad) = %v, %v", got, err)
	}
	for _, detail := range []string{`sheet="Sheet1"`, "row=2", `column="B"`} {
		if !strings.Contains(err.Error(), detail) {
			t.Errorf("Read(bad) error = %v, missing %s", err, detail)
		}
	}
}

func TestDecodeReportsFirstInvalidColumn(t *testing.T) {
	type row struct {
		Second int `excel:"B"`
		First  int `excel:"A"`
	}
	sheet := testSheet(t, map[string]string{"A1": "bad-a", "B1": "bad-b"})
	_, err := Decode[row](sheet)
	cause, ok := errors.AsType[*strconv.NumError](err)
	if !errors.Is(err, ErrDecode) || !ok || cause.Num != "bad-a" {
		t.Fatalf("Decode() error = %v, want the failure in column A", err)
	}
}

func TestDecodePointerAndScalarTypes(t *testing.T) {
	type row struct {
		S string  `excel:"A"`
		B bool    `excel:"B"`
		I int     `excel:"C"`
		U uint16  `excel:"D"`
		F float64 `excel:"E"`
	}
	sheet := testSheet(t, map[string]string{
		"A1": "hello", "B1": "true", "C1": "-8", "D1": "16", "E1": "3.5",
		"A2": "only-name", "B2": "", "C2": "0",
	})
	got, err := Decode[*row](sheet)
	if err != nil || len(got) != 2 || got[0] == nil || got[1] == nil {
		t.Fatalf("Decode() = %v, %v", got, err)
	}
	if *got[0] != (row{"hello", true, -8, 16, 3.5}) || *got[1] != (row{S: "only-name"}) {
		t.Fatalf("rows = %+v, %+v", *got[0], *got[1])
	}
}

func TestDecodeInvalidTargets(t *testing.T) {
	type unsupported struct {
		Value complex64 `excel:"A"`
	}
	sheet := testSheet(t, map[string]string{"A1": "1"})
	if _, err := Decode[struct {
		name string `excel:"A"`
	}](sheet); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("private field: %v", err)
	}
	if _, err := Decode[unsupported](sheet); !errors.Is(err, ErrDecode) {
		t.Fatalf("unsupported type: %v", err)
	}
}

func TestDecodeColumnTags(t *testing.T) {
	type taggedRow struct {
		A  string `excel:"A"`
		Z  string `excel:"Z"`
		AA string `excel:"AA"`
		AB string `excel:" ab "`
	}

	sheet := testSheet(t, map[string]string{"A1": "a", "Z1": "z", "AA1": "aa", "AB1": "ab"})
	got, err := Decode[taggedRow](sheet)
	if err != nil || len(got) != 1 {
		t.Fatalf("Decode() = %v, %v", got, err)
	}
	want := taggedRow{A: "a", Z: "z", AA: "aa", AB: "ab"}
	if got[0] != want {
		t.Fatalf("Decode() = %+v, want %+v", got[0], want)
	}
}

func TestDecodeRejectsInvalidColumnTag(t *testing.T) {
	type invalidName struct {
		Value string `excel:"A1"`
	}
	type blankName struct {
		Value string `excel:" "`
	}
	type outOfRange struct {
		Value string `excel:"XFE"`
	}

	t.Run("invalid name", func(t *testing.T) { assertInvalidTag[invalidName](t) })
	t.Run("blank name", func(t *testing.T) { assertInvalidTag[blankName](t) })
	t.Run("out of range", func(t *testing.T) { assertInvalidTag[outOfRange](t) })
}

func TestDecodeEmptySheetValidatesTarget(t *testing.T) {
	sheet := testSheet(t, nil)
	if _, err := Decode[int](sheet); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid target: %v", err)
	}
	if rows, err := Decode[Person](sheet); err != nil || len(rows) != 0 {
		t.Fatalf("valid target: %v, %v", rows, err)
	}
}

func assertInvalidTag[T any](t *testing.T) {
	t.Helper()
	if _, err := Decode[T](testSheet(t, nil)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Decode() error = %v", err)
	}
}

func testSheet(t *testing.T, cells map[string]string) *Sheet {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	for cell, value := range cells {
		setCellValue(t, f, cell, value)
	}
	data, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	wb, err := OpenReader(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeWorkbook(t, wb) })
	return wb.Sheet("Sheet1")
}

func TestInvalidColumnPreservesCause(t *testing.T) {
	type row struct {
		Value string `excel:"XFE"`
	}
	_, err := Decode[row](testSheet(t, nil))
	if !errors.Is(err, ErrInvalidInput) || !errors.Is(err, excelize.ErrColumnNumber) {
		t.Fatalf("Decode() error = %v", err)
	}
}
