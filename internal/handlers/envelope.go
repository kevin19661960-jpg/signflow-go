package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type EnvelopeHandler struct{ DB *sql.DB }

type Envelope struct {
	ID          string  `json:"id"`
	OwnerID     string  `json:"owner_id"`
	Title       string  `json:"title"`
	Message     string  `json:"message"`
	Status      string  `json:"status"`
	FilePath    string  `json:"file_path"`
	FileName    string  `json:"file_name"`
	PageCount   int     `json:"page_count"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	CompletedAt *string `json:"completed_at"`
}

type Recipient struct {
	ID         string  `json:"id"`
	EnvelopeID string  `json:"envelope_id"`
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	SignOrder  int     `json:"sign_order"`
	Status     string  `json:"status"`
	Token      string  `json:"token"`
	SignedAt   *string `json:"signed_at"`
	IPAddress  string  `json:"ip_address"`
	CreatedAt  string  `json:"created_at"`
}

type Field struct {
	ID          string  `json:"id"`
	EnvelopeID  string  `json:"envelope_id"`
	RecipientID string  `json:"recipient_id"`
	Type        string  `json:"type"`
	Page        int     `json:"page"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	Value       string  `json:"value"`
	Required    int     `json:"required"`
}

func addAudit(db *sql.DB, envelopeID, actorName, action, ip string) {
	db.Exec(`INSERT INTO audit_events (id,envelope_id,actor_name,action,ip_address) VALUES (?,?,?,?,?)`,
		uuid.NewString(), envelopeID, actorName, action, ip)
}

func (h *EnvelopeHandler) List(w http.ResponseWriter, r *http.Request) {
	uid := getUserID(r)
	rows, err := h.DB.Query(`SELECT id,owner_id,title,message,status,file_path,file_name,page_count,created_at,updated_at,completed_at FROM envelopes WHERE owner_id=? ORDER BY created_at DESC`, uid)
	if err != nil {
		jsonError(w, "db error", 500)
		return
	}
	defer rows.Close()
	var envs []Envelope
	for rows.Next() {
		var e Envelope
		rows.Scan(&e.ID, &e.OwnerID, &e.Title, &e.Message, &e.Status, &e.FilePath, &e.FileName, &e.PageCount, &e.CreatedAt, &e.UpdatedAt, &e.CompletedAt)
		envs = append(envs, e)
	}
	if envs == nil {
		envs = []Envelope{}
	}
	jsonOK(w, envs)
}

func (h *EnvelopeHandler) Create(w http.ResponseWriter, r *http.Request) {
	uid := getUserID(r)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, "invalid form", http.StatusBadRequest)
		return
	}
	title := r.FormValue("title")
	message := r.FormValue("message")
	pageCountStr := r.FormValue("page_count")
	if title == "" {
		jsonError(w, "title required", http.StatusBadRequest)
		return
	}
	pageCount := 1
	if n, err := strconv.Atoi(pageCountStr); err == nil && n > 0 {
		pageCount = n
	}
	file, fh, err := r.FormFile("file")
	if err != nil {
		jsonError(w, "file required", http.StatusBadRequest)
		return
	}
	defer file.Close()
	id := uuid.NewString()
	filePath := fmt.Sprintf("uploads/%s.pdf", id)
	out, err := os.Create(filePath)
	if err != nil {
		jsonError(w, "could not save file", 500)
		return
	}
	defer out.Close()
	io.Copy(out, file)

	_, err = h.DB.Exec(`INSERT INTO envelopes (id,owner_id,title,message,status,file_path,file_name,page_count) VALUES (?,?,?,?,'draft',?,?,?)`,
		id, uid, title, message, filePath, fh.Filename, pageCount)
	if err != nil {
		jsonError(w, "db error", 500)
		return
	}
	// get owner name for audit
	var ownerName string
	h.DB.QueryRow(`SELECT name FROM users WHERE id=?`, uid).Scan(&ownerName)
	addAudit(h.DB, id, ownerName, "created", r.RemoteAddr)
	h.getEnvelopeByID(w, id)
}

func (h *EnvelopeHandler) getEnvelopeByID(w http.ResponseWriter, id string) {
	var e Envelope
	err := h.DB.QueryRow(`SELECT id,owner_id,title,message,status,file_path,file_name,page_count,created_at,updated_at,completed_at FROM envelopes WHERE id=?`, id).
		Scan(&e.ID, &e.OwnerID, &e.Title, &e.Message, &e.Status, &e.FilePath, &e.FileName, &e.PageCount, &e.CreatedAt, &e.UpdatedAt, &e.CompletedAt)
	if err != nil {
		jsonError(w, "not found", 404)
		return
	}
	jsonOK(w, e)
}

func (h *EnvelopeHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	var e Envelope
	err := h.DB.QueryRow(`SELECT id,owner_id,title,message,status,file_path,file_name,page_count,created_at,updated_at,completed_at FROM envelopes WHERE id=? AND owner_id=?`, id, uid).
		Scan(&e.ID, &e.OwnerID, &e.Title, &e.Message, &e.Status, &e.FilePath, &e.FileName, &e.PageCount, &e.CreatedAt, &e.UpdatedAt, &e.CompletedAt)
	if err != nil {
		jsonError(w, "not found", 404)
		return
	}
	// also get recipients and fields
	recipients := h.getRecipients(id)
	fields := h.getFields(id)
	jsonOK(w, map[string]interface{}{
		"envelope":   e,
		"recipients": recipients,
		"fields":     fields,
	})
}

func (h *EnvelopeHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	res, err := h.DB.Exec(`DELETE FROM envelopes WHERE id=? AND owner_id=? AND status='draft'`, id, uid)
	if err != nil {
		jsonError(w, "db error", 500)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		jsonError(w, "not found or cannot delete", 404)
		return
	}
	jsonOK(w, map[string]string{"status": "deleted"})
}

func (h *EnvelopeHandler) Send(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	// verify ownership and draft status
	var status string
	err := h.DB.QueryRow(`SELECT status FROM envelopes WHERE id=? AND owner_id=?`, id, uid).Scan(&status)
	if err != nil {
		jsonError(w, "not found", 404)
		return
	}
	if status != "draft" {
		jsonError(w, "envelope already sent", http.StatusBadRequest)
		return
	}
	// validate recipients
	recipients := h.getRecipients(id)
	if len(recipients) == 0 {
		jsonError(w, "at least one recipient required", http.StatusBadRequest)
		return
	}
	// validate each recipient has at least one field
	for _, rec := range recipients {
		var count int
		h.DB.QueryRow(`SELECT COUNT(*) FROM fields WHERE envelope_id=? AND recipient_id=?`, id, rec.ID).Scan(&count)
		if count == 0 {
			jsonError(w, fmt.Sprintf("recipient %s has no fields", rec.Name), http.StatusBadRequest)
			return
		}
	}
	// set envelope to sent
	h.DB.Exec(`UPDATE envelopes SET status='sent', updated_at=? WHERE id=?`, time.Now().Format(time.RFC3339), id)
	// activate first sign_order recipients
	var minOrder int
	h.DB.QueryRow(`SELECT MIN(sign_order) FROM recipients WHERE envelope_id=?`, id).Scan(&minOrder)
	h.DB.Exec(`UPDATE recipients SET status='sent' WHERE envelope_id=? AND sign_order=?`, id, minOrder)

	var ownerName string
	h.DB.QueryRow(`SELECT name FROM users WHERE id=?`, uid).Scan(&ownerName)
	addAudit(h.DB, id, ownerName, "sent", r.RemoteAddr)
	jsonOK(w, map[string]string{"status": "sent"})
}

func (h *EnvelopeHandler) Void(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	res, err := h.DB.Exec(`UPDATE envelopes SET status='voided', updated_at=? WHERE id=? AND owner_id=? AND status IN ('draft','sent')`,
		time.Now().Format(time.RFC3339), id, uid)
	if err != nil {
		jsonError(w, "db error", 500)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		jsonError(w, "not found or cannot void", 404)
		return
	}
	var ownerName string
	h.DB.QueryRow(`SELECT name FROM users WHERE id=?`, uid).Scan(&ownerName)
	addAudit(h.DB, id, ownerName, "voided", r.RemoteAddr)
	jsonOK(w, map[string]string{"status": "voided"})
}

func (h *EnvelopeHandler) GetDocument(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	var filePath string
	err := h.DB.QueryRow(`SELECT file_path FROM envelopes WHERE id=? AND owner_id=?`, id, uid).Scan(&filePath)
	if err != nil {
		jsonError(w, "not found", 404)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	http.ServeFile(w, r, filePath)
}

func (h *EnvelopeHandler) GetAudit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	var ownerID string
	err := h.DB.QueryRow(`SELECT owner_id FROM envelopes WHERE id=?`, id).Scan(&ownerID)
	if err != nil || ownerID != uid {
		jsonError(w, "not found", 404)
		return
	}
	rows, _ := h.DB.Query(`SELECT id,envelope_id,actor_name,action,ip_address,created_at FROM audit_events WHERE envelope_id=? ORDER BY created_at ASC`, id)
	defer rows.Close()
	type AuditEvent struct {
		ID         string `json:"id"`
		EnvelopeID string `json:"envelope_id"`
		ActorName  string `json:"actor_name"`
		Action     string `json:"action"`
		IPAddress  string `json:"ip_address"`
		CreatedAt  string `json:"created_at"`
	}
	var events []AuditEvent
	for rows.Next() {
		var e AuditEvent
		rows.Scan(&e.ID, &e.EnvelopeID, &e.ActorName, &e.Action, &e.IPAddress, &e.CreatedAt)
		events = append(events, e)
	}
	if events == nil {
		events = []AuditEvent{}
	}
	jsonOK(w, events)
}

func (h *EnvelopeHandler) AddRecipient(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	var ownerID, status string
	err := h.DB.QueryRow(`SELECT owner_id,status FROM envelopes WHERE id=?`, id).Scan(&ownerID, &status)
	if err != nil || ownerID != uid {
		jsonError(w, "not found", 404)
		return
	}
	if status != "draft" {
		jsonError(w, "envelope already sent", http.StatusBadRequest)
		return
	}
	var req struct {
		Name      string `json:"name"`
		Email     string `json:"email"`
		SignOrder int    `json:"sign_order"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Email == "" {
		jsonError(w, "name and email required", http.StatusBadRequest)
		return
	}
	if req.SignOrder <= 0 {
		req.SignOrder = 1
	}
	rid := uuid.NewString()
	token := uuid.NewString()
	h.DB.Exec(`INSERT INTO recipients (id,envelope_id,name,email,sign_order,status,token) VALUES (?,?,?,?,?,'pending',?)`,
		rid, id, req.Name, req.Email, req.SignOrder, token)
	var rec Recipient
	h.DB.QueryRow(`SELECT id,envelope_id,name,email,sign_order,status,token,signed_at,COALESCE(ip_address,''),created_at FROM recipients WHERE id=?`, rid).
		Scan(&rec.ID, &rec.EnvelopeID, &rec.Name, &rec.Email, &rec.SignOrder, &rec.Status, &rec.Token, &rec.SignedAt, &rec.IPAddress, &rec.CreatedAt)
	jsonOK(w, rec)
}

func (h *EnvelopeHandler) DeleteRecipient(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rid := chi.URLParam(r, "rid")
	uid := getUserID(r)
	var ownerID string
	h.DB.QueryRow(`SELECT owner_id FROM envelopes WHERE id=?`, id).Scan(&ownerID)
	if ownerID != uid {
		jsonError(w, "not found", 404)
		return
	}
	h.DB.Exec(`DELETE FROM fields WHERE envelope_id=? AND recipient_id=?`, id, rid)
	h.DB.Exec(`DELETE FROM recipients WHERE id=? AND envelope_id=?`, rid, id)
	jsonOK(w, map[string]string{"status": "deleted"})
}

func (h *EnvelopeHandler) AddField(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	uid := getUserID(r)
	var ownerID string
	h.DB.QueryRow(`SELECT owner_id FROM envelopes WHERE id=?`, id).Scan(&ownerID)
	if ownerID != uid {
		jsonError(w, "not found", 404)
		return
	}
	var req struct {
		RecipientID string  `json:"recipient_id"`
		Type        string  `json:"type"`
		Page        int     `json:"page"`
		X           float64 `json:"x"`
		Y           float64 `json:"y"`
		Width       float64 `json:"width"`
		Height      float64 `json:"height"`
		Required    int     `json:"required"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request", http.StatusBadRequest)
		return
	}
	fid := uuid.NewString()
	if req.Required == 0 {
		req.Required = 1
	}
	h.DB.Exec(`INSERT INTO fields (id,envelope_id,recipient_id,type,page,x,y,width,height,required) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		fid, id, req.RecipientID, req.Type, req.Page, req.X, req.Y, req.Width, req.Height, req.Required)
	var f Field
	h.DB.QueryRow(`SELECT id,envelope_id,recipient_id,type,page,x,y,width,height,value,required FROM fields WHERE id=?`, fid).
		Scan(&f.ID, &f.EnvelopeID, &f.RecipientID, &f.Type, &f.Page, &f.X, &f.Y, &f.Width, &f.Height, &f.Value, &f.Required)
	jsonOK(w, f)
}

func (h *EnvelopeHandler) DeleteField(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	fid := chi.URLParam(r, "fid")
	uid := getUserID(r)
	var ownerID string
	h.DB.QueryRow(`SELECT owner_id FROM envelopes WHERE id=?`, id).Scan(&ownerID)
	if ownerID != uid {
		jsonError(w, "not found", 404)
		return
	}
	h.DB.Exec(`DELETE FROM fields WHERE id=? AND envelope_id=?`, fid, id)
	jsonOK(w, map[string]string{"status": "deleted"})
}

func (h *EnvelopeHandler) getRecipients(envelopeID string) []Recipient {
	rows, _ := h.DB.Query(`SELECT id,envelope_id,name,email,sign_order,status,token,signed_at,COALESCE(ip_address,''),created_at FROM recipients WHERE envelope_id=? ORDER BY sign_order ASC`, envelopeID)
	defer rows.Close()
	var recs []Recipient
	for rows.Next() {
		var rec Recipient
		rows.Scan(&rec.ID, &rec.EnvelopeID, &rec.Name, &rec.Email, &rec.SignOrder, &rec.Status, &rec.Token, &rec.SignedAt, &rec.IPAddress, &rec.CreatedAt)
		recs = append(recs, rec)
	}
	if recs == nil {
		recs = []Recipient{}
	}
	return recs
}

func (h *EnvelopeHandler) getFields(envelopeID string) []Field {
	rows, _ := h.DB.Query(`SELECT id,envelope_id,recipient_id,type,page,x,y,width,height,value,required FROM fields WHERE envelope_id=?`, envelopeID)
	defer rows.Close()
	var fields []Field
	for rows.Next() {
		var f Field
		rows.Scan(&f.ID, &f.EnvelopeID, &f.RecipientID, &f.Type, &f.Page, &f.X, &f.Y, &f.Width, &f.Height, &f.Value, &f.Required)
		fields = append(fields, f)
	}
	if fields == nil {
		fields = []Field{}
	}
	return fields
}
