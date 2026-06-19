package handlers

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type PDFHandler struct{ DB *sql.DB }

func (h *PDFHandler) Download(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)

	var env Envelope
	err := h.DB.QueryRow(`SELECT id,owner_id,title,message,status,file_path,file_name,page_count,created_at,updated_at,completed_at FROM envelopes WHERE id=? AND owner_id=?`, id, uid).
		Scan(&env.ID, &env.OwnerID, &env.Title, &env.Message, &env.Status, &env.FilePath, &env.FileName, &env.PageCount, &env.CreatedAt, &env.UpdatedAt, &env.CompletedAt)
	if err != nil {
		jsonError(w, "not found", 404)
		return
	}

	pdfBytes, err := os.ReadFile(env.FilePath)
	if err != nil {
		jsonError(w, "could not read file", 500)
		return
	}

	rows, _ := h.DB.Query(`SELECT id,type,page,x,y,width,height,value FROM fields WHERE envelope_id=? AND value != ''`, id)
	defer rows.Close()

	type FieldStamp struct {
		ID    string
		Type  string
		Page  int
		X, Y  float64
		W, H  float64
		Value string
	}
	var stamps []FieldStamp
	for rows.Next() {
		var s FieldStamp
		rows.Scan(&s.ID, &s.Type, &s.Page, &s.X, &s.Y, &s.W, &s.H, &s.Value)
		stamps = append(stamps, s)
	}

	if len(stamps) == 0 {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, env.FileName))
		w.Write(pdfBytes)
		return
	}

	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed

	resultPDF := pdfBytes

	for _, s := range stamps {
		if s.Value == "" {
			continue
		}

		// PDF y origin is bottom-left; browser is top-left
		// convert: pdfY% = 100 - browserY% - height%
		pdfY := 100.0 - s.Y - s.H

		pageStr := fmt.Sprintf("%d", s.Page)

		if s.Type == "signature" || s.Type == "initials" {
			b64data := s.Value
			if idx := strings.Index(b64data, ","); idx != -1 {
				b64data = b64data[idx+1:]
			}
			imgData, err := base64.StdEncoding.DecodeString(b64data)
			if err != nil {
				continue
			}

			desc := fmt.Sprintf("pos:bl, off:%.2f %.2f, sc:%.4f rel, op:1, rot:0",
				s.X/100.0, pdfY/100.0, s.W/100.0)

			reader := bytes.NewReader(imgData)
			wm, err := api.ImageWatermarkForReader(reader, desc, true, false, types.POINTS)
			if err != nil {
				continue
			}
			in := bytes.NewReader(resultPDF)
			var out bytes.Buffer
			if err := api.AddWatermarks(in, &out, []string{pageStr}, wm, conf); err == nil {
				resultPDF = out.Bytes()
			}
		} else {
			// text/date field
			desc := fmt.Sprintf("font:Helvetica, points:10, scale:1 abs, color:#000000, pos:tl, off:%.4f %.4f, op:1, rot:0",
				s.X/100.0, pdfY/100.0)
			wm, err := api.TextWatermark(s.Value, desc, true, false, types.POINTS)
			if err != nil {
				continue
			}
			in := bytes.NewReader(resultPDF)
			var out bytes.Buffer
			if err := api.AddWatermarks(in, &out, []string{pageStr}, wm, conf); err == nil {
				resultPDF = out.Bytes()
			}
		}
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="signed-%s"`, env.FileName))
	w.Write(resultPDF)
}
