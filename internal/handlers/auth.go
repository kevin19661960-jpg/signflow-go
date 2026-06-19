package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"docusign-clone/internal/auth"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct{ DB *sql.DB }

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func jsonOK(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request", http.StatusBadRequest)
		return
	}
	if req.Email == "" || req.Password == "" || req.Name == "" {
		jsonError(w, "name, email and password required", http.StatusBadRequest)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		jsonError(w, "internal error", http.StatusInternalServerError)
		return
	}
	id := uuid.NewString()
	_, err = h.DB.Exec(`INSERT INTO users (id,email,name,password_hash) VALUES (?,?,?,?)`,
		id, req.Email, req.Name, string(hash))
	if err != nil {
		jsonError(w, "email already registered", http.StatusConflict)
		return
	}
	token, _ := auth.Sign(id)
	jsonOK(w, map[string]string{"token": token, "id": id, "name": req.Name, "email": req.Email})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request", http.StatusBadRequest)
		return
	}
	var id, name, hash string
	err := h.DB.QueryRow(`SELECT id,name,password_hash FROM users WHERE email=?`, req.Email).
		Scan(&id, &name, &hash)
	if err != nil {
		jsonError(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		jsonError(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	token, _ := auth.Sign(id)
	jsonOK(w, map[string]string{"token": token, "id": id, "name": name, "email": req.Email})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	uid := getUserID(r)
	var id, name, email string
	err := h.DB.QueryRow(`SELECT id,name,email FROM users WHERE id=?`, uid).Scan(&id, &name, &email)
	if err != nil {
		jsonError(w, "not found", http.StatusNotFound)
		return
	}
	jsonOK(w, map[string]string{"id": id, "name": name, "email": email})
}
