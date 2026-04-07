package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/authz"
	"github.com/swingscore/swing-score-api/internal/models"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const (
	judgesImportTemplateFilename = "judges-template.xlsx"
	judgesImportSheetName        = "Sheet1"
)

// DownloadJudgesImportTemplate returns an xlsx template: Name, Email (optional column). Row 1 = header.
func (h *EventJudgesHandler) DownloadJudgesImportTemplate(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	eventIDStr := chi.URLParam(r, "eventId")
	eventID, err := uuid.Parse(eventIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event id")
		return
	}
	if _, err := authz.EventOwnedByUser(h.DB, userID, eventID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "event not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get event")
		return
	}

	f := excelize.NewFile()
	defer f.Close()

	headers := []string{"Name", "Email"}
	exampleRows := [][]string{
		{"Jane Judge", "jane@example.com"},
		{"John Judge", "john@example.com"},
	}
	for col, name := range headers {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		_ = f.SetCellValue(judgesImportSheetName, cell, name)
	}
	for rowIdx, example := range exampleRows {
		for col, val := range example {
			cell, _ := excelize.CoordinatesToCellName(col+1, rowIdx+2)
			_ = f.SetCellValue(judgesImportSheetName, cell, val)
		}
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to generate template")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+judgesImportTemplateFilename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// ImportJudges parses xlsx from multipart form "file". Columns: Name (required), Email (optional). Header row 1; data from row 2.
func (h *EventJudgesHandler) ImportJudges(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	eventIDStr := chi.URLParam(r, "eventId")
	eventID, err := uuid.Parse(eventIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event id")
		return
	}
	if _, err := authz.EventOwnedByUser(h.DB, userID, eventID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "event not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get event")
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to parse form or file too large")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	excelFile, err := excelize.OpenReader(file)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid Excel file")
		return
	}
	defer excelFile.Close()

	sheets := excelFile.GetSheetList()
	if len(sheets) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Excel file has no sheets")
		return
	}
	rows, err := excelFile.GetRows(sheets[0])
	if err != nil || len(rows) < 2 {
		writeJSONError(w, http.StatusBadRequest, "Excel must have a header row and at least one data row")
		return
	}
	header := rows[0]
	findCol := func(names ...string) int {
		for i, cell := range header {
			for _, n := range names {
				if cell == n {
					return i
				}
			}
		}
		return -1
	}
	nameCol := findCol("Name", "name")
	emailCol := findCol("Email", "email")
	if nameCol < 0 {
		nameCol = 0
	}
	if emailCol < 0 {
		emailCol = 1
	}

	type rowError struct {
		Row   int    `json:"row"`
		Error string `json:"error"`
	}
	var created int
	errorsList := make([]rowError, 0)
	get := func(row []string, col int) string {
		if col < 0 || col >= len(row) {
			return ""
		}
		return row[col]
	}

	for i := 1; i < len(rows); i++ {
		row := rows[i]
		name := strings.TrimSpace(get(row, nameCol))
		email := strings.TrimSpace(get(row, emailCol))
		if name == "" && email == "" {
			continue
		}
		if name == "" {
			errorsList = append(errorsList, rowError{Row: i + 1, Error: "name is required"})
			continue
		}
		judge := models.Judge{EventID: eventID, Name: name, Email: email}
		if err := h.DB.Omit("ID").Create(&judge).Error; err != nil {
			errorsList = append(errorsList, rowError{Row: i + 1, Error: err.Error()})
			continue
		}
		created++
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"created": created,
		"errors":  errorsList,
	})
}
