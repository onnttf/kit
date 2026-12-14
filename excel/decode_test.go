package excel

import (
	"errors"
	"reflect"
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
	bad := t.TempDir() + "/bad.xlsx"
	if err := f.SaveAs(bad); err != nil {
		t.Fatalf("SaveAs() error = %v", err)
	}
	got, err := Read[Person](bad, "Sheet1")
	var parseErr *strconv.NumError
	if got != nil || !errors.Is(err, ErrDecode) || !errors.As(err, &parseErr) {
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
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	setCellValue(t, f, "A1", "bad-a")
	setCellValue(t, f, "B1", "bad-b")
	data, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	bad, err := OpenReader(data)
	if err != nil {
		t.Fatal(err)
	}
	defer closeWorkbook(t, bad)
	for range 32 {
		_, err := Decode[row](bad.Sheet("Sheet1"))
		var cause *strconv.NumError
		if !errors.Is(err, ErrDecode) || !errors.As(err, &cause) || cause.Num != "bad-a" {
			t.Fatalf("Decode() error = %v, want the failure in column A", err)
		}
	}
}

type allTypesRow struct {
	S string  `excel:"A"`
	B bool    `excel:"B"`
	I int     `excel:"C"`
	U uint16  `excel:"D"`
	F float64 `excel:"E"`
}

func TestDecodePointerAndScalarTypes(t *testing.T) {
	got, err := decodeRow[*allTypesRow]([]string{
		"hello",
		"true",
		"-8",
		"16",
		"3.5",
	})
	if err != nil {
		t.Fatalf("decodeRow() error = %v", err)
	}
	want := &allTypesRow{
		S: "hello",
		B: true,
		I: -8,
		U: 16,
		F: 3.5,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decodeRow() = %+v, want %+v", got, want)
	}
}

func TestDecodeSkipsMissingAndEmptyCells(t *testing.T) {
	got, err := decodeRow[allTypesRow]([]string{"only-name", ""})
	if err != nil {
		t.Fatalf("decodeRow() error = %v", err)
	}
	if got.S != "only-name" || got.B || got.I != 0 || got.U != 0 || got.F != 0 {
		t.Fatalf("decodeRow() = %+v", got)
	}
}

func TestDecodeInvalidTargetsAndTags(t *testing.T) {
	if _, err := decodeRow[int]([]string{"1"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("decodeRow[int]() error = %v", err)
	}

	type privateField struct {
		name string `excel:"A"`
	}
	private := privateField{name: "x"}
	_ = private.name
	if _, err := decodeRow[privateField]([]string{"x"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("decodeRow[privateField]() error = %v", err)
	}

	type invalidColumn struct {
		Name string `excel:"A1"`
	}
	if _, err := decodeRow[invalidColumn]([]string{"x"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("decodeRow[invalidColumn]() error = %v", err)
	}

	type unsupported struct {
		Value complex64 `excel:"A"`
	}
	if _, err := decodeRow[unsupported]([]string{"1"}); !errors.Is(err, ErrDecode) {
		t.Fatalf("decodeRow[unsupported]() error = %v", err)
	}
}

func TestDecodeColumnTags(t *testing.T) {
	type taggedRow struct {
		A  string `excel:"A"`
		Z  string `excel:"Z"`
		AA string `excel:"AA"`
		AB string `excel:" ab "`
	}

	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	for cell, value := range map[string]string{"A1": "a", "Z1": "z", "AA1": "aa", "AB1": "ab"} {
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
	defer closeWorkbook(t, wb)

	got, err := Decode[taggedRow](wb.Sheet("Sheet1"))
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

func assertInvalidTag[T any](t *testing.T) {
	t.Helper()
	if _, err := decodeRow[T]([]string{"x"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("decodeRow() error = %v", err)
	}
}
