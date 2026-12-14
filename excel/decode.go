package excel

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/xuri/excelize/v2"
)

const (
	tagKey          = "excel"
	maxColumnNumber = 16384
)

var structCache sync.Map

type fieldInfo struct {
	index  int
	column int
}

type structInfo struct {
	typ    reflect.Type
	ptr    bool
	fields []fieldInfo
}

func Read[T any](path, sheet string) (result []T, err error) {
	wb, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := wb.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
	}()
	return Decode[T](wb.Sheet(sheet))
}

func Decode[T any](s *Sheet) ([]T, error) {
	var out []T
	if err := s.Scan(func(index int, row []string) error {
		v, err := decodeRow[T](row)
		if err != nil {
			return fmt.Errorf("excel: decode row: sheet=%q row=%d: %w", s.name, index, err)
		}
		out = append(out, v)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeRow[T any](row []string) (T, error) {
	info, err := getStructInfo[T]()
	if err != nil {
		var zero T
		return zero, err
	}
	v := reflect.New(info.typ).Elem()

	for _, f := range info.fields {
		if f.column >= len(row) {
			break
		}
		if err := setField(v.Field(f.index), row[f.column]); err != nil {
			name, _ := excelize.ColumnNumberToName(f.column + 1)
			var zero T
			return zero, fmt.Errorf("%w: column=%q: %w", ErrDecode, name, err)
		}
	}

	var result T
	dst := reflect.ValueOf(&result).Elem()
	if info.ptr {
		dst.Set(v.Addr())
		return result, nil
	}
	dst.Set(v)
	return result, nil
}

func getStructInfo[T any]() (structInfo, error) {
	typ := reflect.TypeFor[T]()
	ptr := typ.Kind() == reflect.Pointer
	if ptr {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return structInfo{}, fmt.Errorf("%w: target is not a struct", ErrInvalidInput)
	}

	if cached, ok := structCache.Load(typ); ok {
		info := cached.(structInfo)
		info.ptr = ptr
		return info, nil
	}

	fields, err := buildFieldIndex(typ)
	if err != nil {
		return structInfo{}, err
	}
	info := structInfo{typ: typ, fields: fields}
	structCache.Store(typ, info)
	info.ptr = ptr
	return info, nil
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
		if field.PkgPath != "" {
			return nil, fmt.Errorf("%w: field=%q", ErrInvalidInput, field.Name)
		}
		number, err := excelize.ColumnNameToNumber(strings.TrimSpace(tag))
		if err != nil || number < 1 || number > maxColumnNumber {
			return nil, fmt.Errorf("%w: column=%q", ErrInvalidInput, tag)
		}
		col := number - 1
		if _, exists := seen[col]; exists {
			name, _ := excelize.ColumnNumberToName(number)
			return nil, fmt.Errorf("%w: duplicate column=%q", ErrInvalidInput, name)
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
	if !v.CanSet() {
		return fmt.Errorf("%w: field is not settable", ErrInvalidInput)
	}
	if s == "" {
		return nil
	}
	return parseValue(v, s)
}

func parseValue(v reflect.Value, s string) error {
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
