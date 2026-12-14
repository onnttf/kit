package excel

import (
	"errors"
	"fmt"
	"io"

	"github.com/xuri/excelize/v2"
)

var (
	ErrInvalidInput = errors.New("excel: invalid input")
	ErrDecode       = errors.New("excel: decode")
)

type Workbook struct {
	file *excelize.File
}

func Open(path string) (*Workbook, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("excel: open file: %w", err)
	}
	return &Workbook{file: f}, nil
}

func OpenReader(r io.Reader) (*Workbook, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("excel: open reader: %w", err)
	}
	return &Workbook{file: f}, nil
}

func (w *Workbook) Close() error {
	if w == nil || w.file == nil {
		return nil
	}
	if err := w.file.Close(); err != nil {
		return fmt.Errorf("excel: close workbook: %w", err)
	}
	return nil
}

func (w *Workbook) Sheets() []string {
	if w == nil || w.file == nil {
		return nil
	}
	return w.file.GetSheetList()
}

func (w *Workbook) Sheet(name string) *Sheet {
	if w == nil {
		return &Sheet{name: name}
	}
	return &Sheet{file: w.file, name: name}
}

type Sheet struct {
	file *excelize.File
	name string
}

func (s *Sheet) Rows() ([][]string, error) {
	if s == nil || s.file == nil {
		return nil, fmt.Errorf("%w: sheet is nil", ErrInvalidInput)
	}
	rows, err := s.file.GetRows(s.name)
	if err != nil {
		return nil, fmt.Errorf("excel: get rows: %w", err)
	}
	return rows, nil
}

func (s *Sheet) Scan(fn func(index int, row []string) error) (err error) {
	if fn == nil {
		return ErrInvalidInput
	}
	if s == nil || s.file == nil {
		return fmt.Errorf("%w: sheet is nil", ErrInvalidInput)
	}
	rows, err := s.file.Rows(s.name)
	if err != nil {
		return fmt.Errorf("excel: scan rows: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("excel: close rows: %w", closeErr))
		}
	}()

	i := 1
	for rows.Next() {
		cols, err := rows.Columns()
		if err != nil {
			return fmt.Errorf("excel: read row: %w", err)
		}
		if err := fn(i, cols); err != nil {
			return err
		}
		i++
	}
	if err := rows.Error(); err != nil {
		return fmt.Errorf("excel: scan rows: %w", err)
	}
	return nil
}
