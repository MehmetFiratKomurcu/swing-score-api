package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/swingscore/swing-score-api/internal/models"
	"github.com/xuri/excelize/v2"
)

const (
	importTemplateFilename = "competitors-template.xlsx"
	importSheetName       = "Sheet1"
)

// DownloadImportTemplate returns an xlsx template for competitors import.
// Columns and example rows depend on competition division_type:
// - fixed_partner: Name, Role, Email, Number, Partner Name; two example rows (lead, follow).
// - random_partner: Name, Role, Email, Number; two example rows (lead, follow).
// - solo: Name, Email, Number; one example row.
func (h *CompetitorsHandler) DownloadImportTemplate(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}

	f := excelize.NewFile()
	defer f.Close()

	var headers []string
	var exampleRows [][]string
	switch comp.DivisionType {
	case "fixed_partner":
		headers = []string{"Name", "Role", "Email", "Number", "Partner Name"}
		exampleRows = [][]string{
			{"Jane Doe", "lead", "jane@example.com", "1", "John Doe"},
			{"John Doe", "follow", "john@example.com", "2", "Jane Doe"},
		}
	case "random_partner":
		headers = []string{"Name", "Role", "Email", "Number"}
		exampleRows = [][]string{
			{"Jane Doe", "lead", "jane@example.com", "1"},
			{"John Doe", "follow", "john@example.com", "2"},
		}
	case "solo":
		headers = []string{"Name", "Email", "Number"}
		exampleRows = [][]string{
			{"Jane Doe", "jane@example.com", "1"},
		}
	default:
		headers = []string{"Name", "Role", "Email", "Number"}
		exampleRows = [][]string{
			{"Jane Doe", "lead", "jane@example.com", "1"},
			{"John Doe", "follow", "john@example.com", "2"},
		}
	}

	for col, name := range headers {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		_ = f.SetCellValue(importSheetName, cell, name)
	}
	for rowIdx, example := range exampleRows {
		for col, val := range example {
			cell, _ := excelize.CoordinatesToCellName(col+1, rowIdx+2)
			_ = f.SetCellValue(importSheetName, cell, val)
		}
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to generate template")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+importTemplateFilename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// ImportCompetitors parses xlsx from multipart form "file". Expected columns: Name, Role, Email (optional), Number (optional), Partner Name (optional).
// Role values are matched case-insensitively (e.g. Lead, LEAD, lead).
// Header row is row 1; data starts row 2.
func (h *CompetitorsHandler) ImportCompetitors(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID

	if err := r.ParseMultipartForm(10 << 20); err != nil { // 10 MB
		writeJSONError(w, http.StatusBadRequest, "failed to parse form or file too large")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	f, err := excelize.OpenReader(file)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid Excel file")
		return
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Excel file has no sheets")
		return
	}
	rows, err := f.GetRows(sheets[0])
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
	roleCol := findCol("Role", "role")
	emailCol := findCol("Email", "email")
	numberCol := findCol("Number", "number")
	partnerCol := findCol("Partner Name", "Partner name", "partner_name")

	// Default column indices depend on division_type (matches template columns).
	switch comp.DivisionType {
	case "solo":
		if nameCol < 0 {
			nameCol = 0
		}
		if emailCol < 0 {
			emailCol = 1
		}
		if numberCol < 0 {
			numberCol = 2
		}
		roleCol = -1
		partnerCol = -1
	case "random_partner":
		if nameCol < 0 {
			nameCol = 0
		}
		if roleCol < 0 {
			roleCol = 1
		}
		if emailCol < 0 {
			emailCol = 2
		}
		if numberCol < 0 {
			numberCol = 3
		}
		partnerCol = -1
	default: // fixed_partner or unknown
		if nameCol < 0 {
			nameCol = 0
		}
		if roleCol < 0 {
			roleCol = 1
		}
		if emailCol < 0 {
			emailCol = 2
		}
		if numberCol < 0 {
			numberCol = 3
		}
		if partnerCol < 0 {
			partnerCol = 4
		}
	}

	type rowError struct {
		Row   int    `json:"row"`
		Error string `json:"error"`
	}
	var created int
	// Non-nil slice so JSON encodes as [] not null (clients expect an array).
	errors := make([]rowError, 0)
	get := func(row []string, col int) string {
		if col < 0 || col >= len(row) {
			return ""
		}
		return row[col]
	}

	var maxNum *int
	h.DB.Model(&models.Competitor{}).Where("competition_id = ?", compID).Select("MAX(number)").Scan(&maxNum)
	nextNumber := 1
	if maxNum != nil {
		nextNumber = *maxNum + 1
	}

	for i := 1; i < len(rows); i++ {
		row := rows[i]
		name := get(row, nameCol)
		role := strings.TrimSpace(get(row, roleCol))
		if name == "" && role == "" {
			continue
		}
		if name == "" {
			errors = append(errors, rowError{Row: i + 1, Error: "name is required"})
			continue
		}
		if comp.DivisionType == "solo" || roleCol < 0 {
			role = "solo"
		} else if role == "" {
			role = "solo"
		} else {
			role = strings.ToLower(role)
		}
		if role != "lead" && role != "follow" && role != "solo" {
			errors = append(errors, rowError{Row: i + 1, Error: "role must be lead, follow, or solo"})
			continue
		}
		email := get(row, emailCol)
		partnerName := ""
		if partnerCol >= 0 {
			partnerName = get(row, partnerCol)
		}
		var number *int
		if numStr := get(row, numberCol); numStr != "" {
			n, err := strconv.Atoi(numStr)
			if err != nil || n < 0 {
				errors = append(errors, rowError{Row: i + 1, Error: "invalid number"})
				continue
			}
			number = &n
			var exists int64
			h.DB.Model(&models.Competitor{}).Where("competition_id = ? AND number = ?", compID, n).Count(&exists)
			if exists > 0 {
				errors = append(errors, rowError{Row: i + 1, Error: "number already in use"})
				continue
			}
		} else if comp.NumberAssignmentMode == "auto" {
			number = &nextNumber
			nextNumber++
		}
		c := models.Competitor{
			CompetitionID: compID,
			Name:          name,
			Role:          role,
			Email:         email,
			Number:        number,
			PartnerName:   partnerName,
		}
		if err := h.DB.Omit("ID").Create(&c).Error; err != nil {
			if isUniqueViolation(err) {
				errors = append(errors, rowError{Row: i + 1, Error: "number already in use"})
			} else {
				errors = append(errors, rowError{Row: i + 1, Error: err.Error()})
			}
			continue
		}
		created++
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"created": created,
		"errors":  errors,
	})
}
