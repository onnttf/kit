package excel

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("excel: open file: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		closeErr := file.Close()
		return nil, errors.Join(fmt.Errorf("excel: stat file: %w", err), closeErr)
	}
	wb, err := openWorkbook(file, info.Size())
	if closeErr := file.Close(); closeErr != nil {
		workbookErr := wb.Close()
		return nil, errors.Join(err, fmt.Errorf("excel: close file: %w", closeErr), workbookErr)
	}
	return wb, err
}

func OpenReader(r io.Reader) (*Workbook, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: reader is nil", ErrInvalidInput)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("excel: read workbook: %w", err)
	}
	reader := bytes.NewReader(data)
	return openWorkbook(reader, reader.Size())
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

func openWorkbook(src io.ReaderAt, size int64) (*Workbook, error) {
	reader := io.NewSectionReader(src, 0, size)
	f, err := excelize.OpenReader(reader)
	if err != nil {
		return nil, fmt.Errorf("excel: open workbook: %w", err)
	}
	wb := &Workbook{file: f}
	if err := validateWorksheets(src, size, f); err != nil {
		closeErr := wb.Close()
		return nil, errors.Join(err, closeErr)
	}
	return wb, nil
}

func validateWorksheets(src io.ReaderAt, size int64, f *excelize.File) error {
	archive, err := zip.NewReader(src, size)
	if err != nil {
		return fmt.Errorf("excel: open archive: %w", err)
	}
	for _, part := range archive.File {
		name := strings.ToLower(strings.ReplaceAll(part.Name, `\`, "/"))
		if !strings.HasPrefix(name, "xl/worksheets/") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		r, err := part.Open()
		if err != nil {
			return fmt.Errorf("excel: open worksheet: part=%q: %w", part.Name, err)
		}
		decoder := xml.NewDecoder(r)
		decoder.CharsetReader = f.CharsetReader
		validationErr := validateWorksheetXML(decoder)
		closeErr := r.Close()
		if err := errors.Join(validationErr, closeErr); err != nil {
			return fmt.Errorf("excel: validate worksheet: part=%q: %w", part.Name, err)
		}
	}
	return nil
}

func validateWorksheetXML(decoder *xml.Decoder) error {
	if err := decoder.Decode(&struct{}{}); err != nil {
		return err
	}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch v := token.(type) {
		case xml.Comment, xml.ProcInst:
			continue
		case xml.CharData:
			if len(bytes.Trim(v, " \t\r\n")) == 0 {
				continue
			}
		}
		return fmt.Errorf("unexpected content after worksheet: offset=%d", decoder.InputOffset())
	}
}

type Sheet struct {
	file *excelize.File
	name string
}

func (s *Sheet) Rows() ([][]string, error) {
	rows := make([][]string, 0)
	err := s.Scan(func(index int, row []string) error {
		if len(row) > 0 {
			for len(rows) < index-1 {
				rows = append(rows, []string{})
			}
			rows = append(rows, row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Sheet) Scan(fn func(index int, row []string) error) (err error) {
	if fn == nil {
		return fmt.Errorf("%w: scan function is nil", ErrInvalidInput)
	}
	if s == nil || s.file == nil {
		return fmt.Errorf("%w: sheet is nil", ErrInvalidInput)
	}
	rows, err := s.file.Rows(s.name)
	if err != nil {
		return fmt.Errorf("excel: scan rows: sheet=%q: %w", s.name, err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("excel: close rows: sheet=%q: %w", s.name, closeErr))
		}
	}()

	i := 1
	for rows.Next() {
		cols, err := rows.Columns()
		if err != nil {
			return fmt.Errorf("excel: read row: sheet=%q row=%d: %w", s.name, i, err)
		}
		if err := fn(i, cols); err != nil {
			return err
		}
		i++
	}
	if err := rows.Error(); err != nil {
		return fmt.Errorf("excel: scan rows: sheet=%q: %w", s.name, err)
	}
	return nil
}
