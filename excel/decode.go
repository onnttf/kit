package excel

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const tagKey = "excel"

func Read[T any](path, sheet string) (result []T, err error) {
	wb, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := wb.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	worksheet := wb.Sheet(sheet)
	return Decode[T](worksheet)
}

func Decode[T any](s *Sheet) ([]T, error) {
	typ := reflect.TypeFor[T]()
	ptr := typ.Kind() == reflect.Pointer
	if ptr {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: expected struct: type=%q", ErrInvalidInput, typ)
	}
	fields, err := buildFieldIndex(typ)
	if err != nil {
		return nil, err
	}
	var out []T
	var zero T
	err = s.Scan(func(index int, row []string) error {
		out = append(out, zero)
		v := reflect.ValueOf(&out[len(out)-1]).Elem()
		if ptr {
			v.Set(reflect.New(typ))
			v = v.Elem()
		}
		for _, field := range fields {
			if field.column >= len(row) {
				break
			}
			if err := setField(v.Field(field.index), row[field.column]); err != nil {
				name, _ := excelize.ColumnNumberToName(field.column + 1)
				return fmt.Errorf("%w: sheet=%q row=%d column=%q: %w", ErrDecode, s.name, index, name, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type fieldInfo struct {
	index  int
	column int
}

func buildFieldIndex(typ reflect.Type) ([]fieldInfo, error) {
	var fields []fieldInfo
	seen := make(map[int]struct{})
	for i := range typ.NumField() {
		field := typ.Field(i)
		tag := field.Tag.Get(tagKey)
		if tag == "" || tag == "-" {
			continue
		}
		if !field.IsExported() {
			return nil, fmt.Errorf("%w: unexported field=%q", ErrInvalidInput, field.Name)
		}
		column := strings.TrimSpace(tag)
		number, err := excelize.ColumnNameToNumber(column)
		if err != nil {
			return nil, fmt.Errorf("%w: field=%q column=%q: %w", ErrInvalidInput, field.Name, tag, err)
		}
		if number < 1 || number > excelize.MaxColumns {
			return nil, fmt.Errorf("%w: field=%q column=%q", ErrInvalidInput, field.Name, tag)
		}
		col := number - 1
		if _, exists := seen[col]; exists {
			name, _ := excelize.ColumnNumberToName(number)
			return nil, fmt.Errorf("%w: duplicate column=%q field=%q", ErrInvalidInput, name, field.Name)
		}
		seen[col] = struct{}{}
		fields = append(fields, fieldInfo{index: i, column: col})
	}
	slices.SortFunc(fields, func(a, b fieldInfo) int {
		return cmp.Compare(a.column, b.column)
	})
	return fields, nil
}

func setField(v reflect.Value, s string) error {
	if s == "" {
		return nil
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(s)
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return err
		}
		v.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, err := strconv.ParseInt(s, 10, v.Type().Bits())
		if err != nil {
			return err
		}
		v.SetInt(i)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, err := strconv.ParseUint(s, 10, v.Type().Bits())
		if err != nil {
			return err
		}
		v.SetUint(u)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(s, v.Type().Bits())
		if err != nil {
			return err
		}
		v.SetFloat(f)
	default:
		return fmt.Errorf("%w: type=%q", ErrInvalidInput, v.Type())
	}
	return nil
}
