package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

type SignHandler struct{ DB *sql.DB }

func (h *SignHandler) GetSignPage(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	var rec Recipient
	err := h.DB.QueryRow(`SELECT id,envelope_id,name,email,sign_order,status,token,signed_at,COALESCE(ip_address,''),created_at FROM recipients WHERE token=?`, token).
		Scan(&rec.ID, &rec.EnvelopeID, &rec.Name, &rec.Email, &rec.SignOrder, &rec.Status, &rec.Token, &rec.SignedAt, &rec.IPAddress, &rec.CreatedAt)
	if err != nil {
		jsonError(w, "invalid link", http.StatusNotFound)
		return
	}
	if rec.Status == "signed" {
		jsonError(w, "already signed", http.StatusGone)
		return
	}
	if rec.Status == "declined" {
		jsonError(w, "declined", http.StatusGone)
		return
	}
	if rec.Status == "pending" {
		jsonError(w, "not yet your turn to sign", http.StatusForbidden)
		return
	}

	var env Envelope
	h.DB.QueryRow(`SELECT id,owner_id,title,message,status,file_path,file_name,page_count,created_at,updated_at,completed_at FROM envelopes WHERE id=?`, rec.EnvelopeID).
		Scan(&env.ID, &env.OwnerID, &env.Title, &env.Message, &env.Status, &env.FilePath, &env.FileName, &env.PageCount, &env.CreatedAt, &env.UpdatedAt, &env.CompletedAt)

	if env.Status == "voided" {
		jsonError(w, "envelope voided", http.StatusGone)
		return
	}

	// get fields for this recipient
	rows, _ := h.DB.Query(`SELECT id,envelope_id,recipient_id,type,page,x,y,width,height,value,required FROM fields WHERE envelope_id=? AND recipient_id=?`, rec.EnvelopeID, rec.ID)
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

	jsonOK(w, map[string]interface{}{
		"recipient": rec,
		"envelope":  env,
		"fields":    fields,
	})
}

func (h *SignHandler) GetDocument(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	var envelopeID string
	err := h.DB.QueryRow(`SELECT envelope_id FROM recipients WHERE token=?`, token).Scan(&envelopeID)
	if err != nil {
		jsonError(w, "invalid link", 404)
		return
	}
	var filePath string
	h.DB.QueryRow(`SELECT file_path FROM envelopes WHERE id=?`, envelopeID).Scan(&filePath)
	w.Header().Set("Content-Type", "application/pdf")
	http.ServeFile(w, r, filePath)
}

func (h *SignHandler) Submit(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	var rec Recipient
	err := h.DB.QueryRow(`SELECT id,envelope_id,name,email,sign_order,status,token,signed_at,COALESCE(ip_address,''),created_at FROM recipients WHERE token=?`, token).
		Scan(&rec.ID, &rec.EnvelopeID, &rec.Name, &rec.Email, &rec.SignOrder, &rec.Status, &rec.Token, &rec.SignedAt, &rec.IPAddress, &rec.CreatedAt)
	if err != nil {
		jsonError(w, "invalid link", 404)
		return
	}
	if rec.Status != "sent" {
		jsonError(w, "cannot sign at this time", http.StatusBadRequest)
		return
	}

	var req struct {
		Fields []struct {
			ID    string `json:"id"`
			Value string `json:"value"`
		} `json:"fields"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request", http.StatusBadRequest)
		return
	}

	// save field values
	for _, fv := range req.Fields {
		h.DB.Exec(`UPDATE fields SET value=? WHERE id=? AND recipient_id=?`, fv.Value, fv.ID, rec.ID)
	}

	now := time.Now().Format(time.RFC3339)
	ip := r.RemoteAddr
	h.DB.Exec(`UPDATE recipients SET status='signed', signed_at=?, ip_address=? WHERE id=?`, now, ip, rec.ID)
	addAudit(h.DB, rec.EnvelopeID, rec.Name, "signed", ip)

	// check if all recipients signed
	var totalCount, signedCount int
	h.DB.QueryRow(`SELECT COUNT(*) FROM recipients WHERE envelope_id=?`, rec.EnvelopeID).Scan(&totalCount)
	h.DB.QueryRow(`SELECT COUNT(*) FROM recipients WHERE envelope_id=? AND status='signed'`, rec.EnvelopeID).Scan(&signedCount)

	if totalCount == signedCount {
		h.DB.Exec(`UPDATE envelopes SET status='completed', completed_at=?, updated_at=? WHERE id=?`, now, now, rec.EnvelopeID)
		addAudit(h.DB, rec.EnvelopeID, "System", "completed", "")
	} else {
		// activate next sign_order
		h.DB.Exec(`UPDATE recipients SET status='sent' WHERE envelope_id=? AND sign_order=(SELECT MIN(sign_order) FROM recipients WHERE envelope_id=? AND status='pending')`,
			rec.EnvelopeID, rec.EnvelopeID)
	}

	jsonOK(w, map[string]string{"status": "signed"})
}

func (h *SignHandler) Decline(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	var rec Recipient
	err := h.DB.QueryRow(`SELECT id,envelope_id,name,email,sign_order,status FROM recipients WHERE token=?`, token).
		Scan(&rec.ID, &rec.EnvelopeID, &rec.Name, &rec.Email, &rec.SignOrder, &rec.Status)
	if err != nil {
		jsonError(w, "invalid link", 404)
		return
	}
	if rec.Status != "sent" {
		jsonError(w, "cannot decline at this time", http.StatusBadRequest)
		return
	}
	ip := r.RemoteAddr
	h.DB.Exec(`UPDATE recipients SET status='declined' WHERE id=?`, rec.ID)
	h.DB.Exec(`UPDATE envelopes SET status='declined', updated_at=? WHERE id=?`, time.Now().Format(time.RFC3339), rec.EnvelopeID)
	addAudit(h.DB, rec.EnvelopeID, rec.Name, "declined", ip)

	// look up owner to also add audit
	var ownerID string
	h.DB.QueryRow(`SELECT owner_id FROM envelopes WHERE id=?`, rec.EnvelopeID).Scan(&ownerID)

	jsonOK(w, map[string]string{"status": "declined"})
}

