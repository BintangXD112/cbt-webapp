// Package csvinput reads bounded, UTF-8 CSV request bodies.
package csvinput

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

type Row struct {
	Line   int
	Fields []string
}

type RowError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func Read(w http.ResponseWriter, req *http.Request, header []string, limit int) ([]Row, int, error) {
	mediaType, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/csv" || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
		return nil, http.StatusUnsupportedMediaType, errors.New("Gunakan text/csv dengan UTF-8.")
	}
	reader := csv.NewReader(http.MaxBytesReader(w, req.Body, 256<<10))
	reader.FieldsPerRecord = len(header)
	first, err := reader.Read()
	if err != nil {
		return nil, errorStatus(err), errors.New("Header CSV tidak valid atau berkas terlalu besar.")
	}
	first[0] = strings.TrimPrefix(first[0], "\uFEFF")
	if !slices.Equal(first, header) {
		return nil, http.StatusBadRequest, errors.New("Header CSV tidak sesuai templat.")
	}
	var rows []Row
	for {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var parse *csv.ParseError
			if errors.As(err, &parse) {
				return nil, errorStatus(err), fmt.Errorf("Struktur CSV tidak valid pada baris %d.", parse.StartLine)
			}
			return nil, errorStatus(err), errors.New("CSV tidak dapat dibaca atau berkas terlalu besar.")
		}
		line, _ := reader.FieldPos(0)
		for _, field := range fields {
			if !utf8.ValidString(field) || strings.ContainsRune(field, 0) {
				return nil, http.StatusBadRequest, fmt.Errorf("Karakter CSV tidak valid pada baris %d.", line)
			}
		}
		if len(rows) == limit {
			return nil, http.StatusRequestEntityTooLarge, fmt.Errorf("CSV dibatasi hingga %d baris data.", limit)
		}
		rows = append(rows, Row{line, fields})
	}
	if len(rows) == 0 {
		return nil, http.StatusBadRequest, errors.New("CSV tidak berisi data.")
	}
	return rows, 0, nil
}

func errorStatus(err error) int {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}
