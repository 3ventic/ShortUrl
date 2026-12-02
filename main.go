package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	rand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

const (
	validChars    = "qwertyuiopasdfghjklzxcvbnmQWERTYUIOPASDFGHJKLZXCVBNM1234567890_-"
	maxRandomPath = 64*64*64*64*64 - 1
)

var (
	schemePattern = regexp.MustCompile(`^[a-z0-9]+://`)
	htmlEscaper   = strings.NewReplacer(
		`"`, "&quot;",
		"&", "&amp;",
		"'", "&#39;",
		"/", "&#47;",
		"<", "&lt;",
		">", "&gt;",
	)
)

type config struct {
	BaseURL           string
	Port              string
	Host              string
	Secret            string
	IncludeHostInPath bool
	DataPath          string
}

type linkResponse struct {
	Status      int    `json:"status"`
	Short       string `json:"short"`
	Destination string `json:"destination"`
}

type errorResponse struct {
	Status int    `json:"status"`
	Msg    string `json:"msg"`
}

type server struct {
	cfg config
	db  *sql.DB
}

func loadConfig() (config, error) {
	cfg := config{
		BaseURL:  os.Getenv("BASE_URL"),
		Port:     envOrDefault("PORT", "8000"),
		Host:     envOrDefault("HOST", "0.0.0.0"),
		Secret:   os.Getenv("SECRET"),
		DataPath: os.Getenv("DATA_PATH"),
	}

	if raw := os.Getenv("INCLUDE_HOST_IN_PATH"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return config{}, fmt.Errorf("invalid INCLUDE_HOST_IN_PATH %q: %w", raw, err)
		}
		cfg.IncludeHostInPath = parsed
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func openDB(dbPath string) (*sql.DB, error) {
	log.Println("Starting DB")

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, err
	}

	_, err = db.Exec("CREATE TABLE IF NOT EXISTS links (path TEXT PRIMARY KEY NOT NULL, destination TEXT NOT NULL, used INT NOT NULL)")
	if err != nil {
		db.Close()
		return nil, err
	}

	log.Println("Started DB")
	return db, nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	pathname := r.URL.Path
	query := r.URL.Query()

	if len(pathname) > 2 && pathname[2] == '.' {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("Not found"))
		return
	}

	if query.Has("secret") && query.Get("secret") == s.cfg.Secret {
		switch pathname {
		case "", "/":
			s.handleFrontPage(w)
		case "/new":
			s.handleNewLink(w, query)
		default:
			writeError(w, http.StatusNotFound, "Not Found")
		}
		return
	}

	if len(pathname) < 2 {
		writeError(w, http.StatusForbidden, "Forbidden to access /")
		return
	}

	s.handleRedirect(w, pathname[1:])
}

func (s *server) handleFrontPage(w http.ResponseWriter) {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8" /><title>Shorten Link</title></head><body>`)
	b.WriteString(`<form  action="`)
	b.WriteString(html.EscapeString(s.cfg.BaseURL))
	b.WriteString(`new" method="GET"><input type="hidden" name="secret" value="`)
	b.WriteString(html.EscapeString(s.cfg.Secret))
	b.WriteString(`" /><input type="text" name="path" placeholder="(optional) path" /><input type="url" name="target" placeholder="target" /><input name="submit" type="submit" value="Create" /></form><ul>`)

	rows, err := s.db.Query("SELECT rowid AS id, path, destination, used FROM links")
	if err != nil {
		log.Println(err)
	} else {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var path, destination string
			var used int64
			if err := rows.Scan(&id, &path, &destination, &used); err != nil {
				log.Println(err)
				continue
			}
			fmt.Fprintf(&b, "<li>%d (%d) %s: %s</li>", id, used, htmlEscaper.Replace(path), htmlEscaper.Replace(destination))
		}
		if err := rows.Err(); err != nil {
			log.Println(err)
		}
	}

	b.WriteString("</ul></body></html>")

	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func (s *server) handleNewLink(w http.ResponseWriter, query url.Values) {
	target := query.Get("target")
	if target == "" {
		writeError(w, http.StatusBadRequest, "Bad Request: Target must be specified")
		return
	}

	if customPath := query.Get("path"); customPath != "" {
		s.saveLink(w, customPath, target)
		return
	}

	var existingPath string
	err := s.db.QueryRow("SELECT path FROM links WHERE destination = ?", target).Scan(&existingPath)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "SQL Error")
		return
	}

	if existingPath != "" {
		writeJSON(w, http.StatusOK, linkResponse{
			Status:      http.StatusOK,
			Short:       s.cfg.BaseURL + existingPath,
			Destination: target,
		})
		return
	}

	s.createRandomLink(w, target)
}

func (s *server) createRandomLink(w http.ResponseWriter, target string) {
	for {
		candidate := numToPath(1 + rand.IntN(maxRandomPath))

		var count int
		err := s.db.QueryRow("SELECT COUNT(1) FROM links WHERE path = ?", candidate).Scan(&count)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "SQL Error")
			return
		}
		if count == 0 {
			s.saveLink(w, candidate, target)
			return
		}
	}
}

func (s *server) saveLink(w http.ResponseWriter, path, target string) {
	if s.cfg.IncludeHostInPath {
		if !schemePattern.MatchString(target) {
			target = "http://" + target
		}
		if parsed, err := url.Parse(target); err == nil && parsed.Hostname() != "" {
			path = parsed.Hostname() + "/" + path
		}
	}

	_, err := s.db.Exec(
		`INSERT INTO links (path, destination, used) VALUES (?, ?, 0)
		 ON CONFLICT(path) DO UPDATE SET destination = excluded.destination`,
		path,
		target,
	)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "SQL Error")
		return
	}

	writeJSON(w, http.StatusOK, linkResponse{
		Status:      http.StatusOK,
		Short:       s.cfg.BaseURL + path,
		Destination: target,
	})
}

func (s *server) handleRedirect(w http.ResponseWriter, path string) {
	var destination string
	err := s.db.QueryRow("SELECT destination FROM links WHERE path = ?", path).Scan(&destination)
	if errors.Is(err, sql.ErrNoRows) || destination == "" {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "SQL Error")
		return
	}

	if _, err := s.db.Exec("UPDATE links SET used = used + 1 WHERE path = ?", path); err != nil {
		log.Println(err)
	}

	w.Header().Set("Content-Type", "text/html")
	w.Header().Set("Location", destination)
	w.WriteHeader(http.StatusMovedPermanently)
	_, _ = fmt.Fprintf(
		w,
		`<script type="text/javascript">window.location.href="%s";</script><a href="%s">Click here to follow redirect.</a>`,
		destination,
		destination,
	)
}

func numToPath(n int) string {
	base := len(validChars)
	if n < base {
		return string(validChars[n])
	}
	return numToPath(n/base) + string(validChars[n%base])
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{
		Status: status,
		Msg:    msg,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		log.Println(err)
	}
}

func main() {
	log.Println("Starting app")

	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}

	db, err := openDB(filepath.Join(cfg.DataPath, "links.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		log.Println("Closing db connection")
		if err := db.Close(); err != nil {
			log.Println(err)
		}
	}()

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           &server{cfg: cfg, db: db},
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Println(err)
		}
	}()

	log.Println("Starting HTTP")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
