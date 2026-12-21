package auth

import (
	"html/template"
	"net/http"
	"path/filepath"
	"strings"

	"KekeziHotelProject/internal/models"
)

type PageData struct {
	LoggedIn bool
	IsHost   bool
	Error    string
	Next     string
}

type Handlers struct {
	manager *Manager
}

func NewHandlers(manager *Manager) *Handlers {
	return &Handlers{manager: manager}
}

func (h *Handlers) HandleLoginPage(w http.ResponseWriter, r *http.Request) {
	if sess, ok := h.manager.ReadSession(r); ok {
		if sess.Role == models.RoleHost {
			http.Redirect(w, r, "/host", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, safeNextPath(r.URL.Query().Get("next"), "/rooms"), http.StatusSeeOther)
		return
	}

	h.renderLogin(w, PageData{
		Next: safeNextPath(r.URL.Query().Get("next"), ""),
	}, http.StatusOK)
}

func (h *Handlers) HandleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderLogin(w, PageData{Error: "Invalid form submission."}, http.StatusBadRequest)
		return
	}

	email := r.FormValue("email")
	password := r.FormValue("password")
	next := safeNextPath(r.FormValue("next"), "")

	if !Allow(r, "login", 20) {
		http.Error(w, "Try again later", 429)
		return
	}
	user, err := h.manager.Authenticate(email, password)
	if err != nil {
		h.renderLogin(w, PageData{
			Error: err.Error(),
			Next:  next,
		}, http.StatusUnauthorized)
		return
	}

	if user.Role == models.RoleCustomer && user.VerifiedAt == nil {
		h.manager.SetVerificationContext(w, user.ID)
		http.Redirect(w, r, "/verify", 303)
		return
	}
	h.manager.SetSessionCookie(w, user)
	if user.Role == models.RoleHost {
		http.Redirect(w, r, "/host", 303)
		return
	}
	http.Redirect(w, r, safeNextPath(next, "/rooms"), http.StatusSeeOther)
}

func (h *Handlers) HandleRegisterSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderLogin(w, PageData{Error: "Invalid registration form."}, http.StatusBadRequest)
		return
	}

	fullName := r.FormValue("full_name")
	if fullName == "" {
		fullName = strings.TrimSpace(r.FormValue("first_name") + " " + r.FormValue("last_name"))
	}
	email := r.FormValue("email")
	phone := r.FormValue("phone")
	password := r.FormValue("password")
	next := safeNextPath(r.FormValue("next"), "")

	dest, err := h.manager.RegisterAndVerify(w, r, Signup{Name: fullName, Email: email, Phone: phone, Password: password, Confirmation: r.PostFormValue("confirm_password")}, nil)
	if err == ErrRegistered {
		dest = "/verify?sent=1"
	} else if err != nil {
		status, msg := 500, "Account registration unavailable."
		if problem, ok := err.(*SignupError); ok {
			status, msg = problem.Status, problem.Message
		}
		h.renderLogin(w, PageData{Error: msg, Next: next}, status)
		return
	}
	http.Redirect(w, r, dest, 303)
}

func (h *Handlers) HandleLogout(w http.ResponseWriter, r *http.Request) {
	h.manager.ClearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handlers) renderLogin(w http.ResponseWriter, data PageData, status int) {
	tmplPath := filepath.Join("web", "templates", "login.html")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(status)
	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func safeNextPath(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return fallback
	}
	return trimmed
}
