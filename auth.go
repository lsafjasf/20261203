package main

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const sessionCookieName = "tracewatch_session"

type demoUser struct {
	Username string
	Password string
	Role     Role
}

type Auth struct {
	mu       sync.RWMutex
	sessions map[string]SessionInfo
	users    []demoUser
	ttl      time.Duration
}

func NewAuthFromEnv() *Auth {
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if adminPassword == "" {
		adminPassword = "admin123"
	}
	investigatorPassword := os.Getenv("INVESTIGATOR_PASSWORD")
	if investigatorPassword == "" {
		investigatorPassword = "investigator123"
	}
	return &Auth{
		sessions: make(map[string]SessionInfo),
		users: []demoUser{
			{Username: "admin", Password: adminPassword, Role: RoleAdmin},
			{Username: "investigator", Password: investigatorPassword, Role: RoleInvestigator},
		},
		ttl: 8 * time.Hour,
	}
}

func (a *Auth) Login(username, password string) (string, SessionInfo, bool) {
	username = strings.TrimSpace(username)
	for _, user := range a.users {
		if subtle.ConstantTimeCompare([]byte(username), []byte(user.Username)) != 1 {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(password), []byte(user.Password)) != 1 {
			return "", SessionInfo{}, false
		}
		sessionID := randomID("sess_", 24)
		info := SessionInfo{
			Username: user.Username,
			Role:     user.Role,
			Expires:  nowUTC().Add(a.ttl),
		}
		a.mu.Lock()
		a.sessions[sessionID] = info
		a.pruneLocked()
		a.mu.Unlock()
		return sessionID, info, true
	}
	return "", SessionInfo{}, false
}

func (a *Auth) Session(r *http.Request) (SessionInfo, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return SessionInfo{}, false
	}
	a.mu.RLock()
	info, ok := a.sessions[cookie.Value]
	a.mu.RUnlock()
	if !ok || nowUTC().After(info.Expires) {
		if ok {
			a.Logout(cookie.Value)
		}
		return SessionInfo{}, false
	}
	return info, true
}

func (a *Auth) SessionID(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (a *Auth) Logout(sessionID string) {
	a.mu.Lock()
	delete(a.sessions, sessionID)
	a.mu.Unlock()
}

func (a *Auth) pruneLocked() {
	now := nowUTC()
	for id, info := range a.sessions {
		if now.After(info.Expires) {
			delete(a.sessions, id)
		}
	}
}

func (a *Auth) SetSessionCookie(w http.ResponseWriter, sessionID string, info SessionInfo) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  info.Expires,
		MaxAge:   int(time.Until(info.Expires).Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}
