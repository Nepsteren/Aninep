package http

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"anime-mvp/backend/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	db  *pgxpool.Pool
	log *zap.Logger
	cfg config.Config
}
type claims struct {
	UserID int64 `json:"uid"`
	jwt.RegisteredClaims
}
type ctxKey string

const userKey ctxKey = "userID"

func New(pool *pgxpool.Pool, logger *zap.Logger, cfg config.Config) http.Handler {
	s := &Server{pool, logger, cfg}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	r.Use(s.accessLog, s.cors)
	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]any{"ok": true}) })
	r.Post("/api/auth/register", s.register)
	r.Post("/api/auth/login", s.login)
	r.Group(func(a chi.Router) {
		a.Use(s.auth)
		a.Get("/api/me", s.me)
		a.Get("/api/profile", s.profile)
		a.Get("/api/history", s.history)
		a.Post("/api/titles/{slug}/comments", s.addComment)
		a.Put("/api/progress", s.saveProgress)
		a.Get("/api/progress/{episodeID}", s.getProgress)
	})
	r.Get("/api/home", s.home)
	r.Get("/api/titles", s.titles)
	r.Get("/api/catalog/options", s.catalogOptions)
	r.Get("/api/titles/random", s.randomTitle)
	r.Get("/api/titles/{slug}", s.title)
	if s.cfg.EnableMockWebhook && s.cfg.AppEnv != "production" {
		r.Post("/api/billing/mock-webhook", s.webhook)
	}
	r.Post("/api/billing/webhook", s.providerWebhook)
	return r
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.log.Info("request", zap.String("method", r.Method), zap.String("path", r.URL.Path), zap.Duration("duration", time.Since(start)))
	})
}
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", s.cfg.CORSOrigin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) token(id int64) (string, error) {
	c := claims{id, jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now())}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(s.cfg.JWTSecret))
}
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := ""
		if c, e := r.Cookie("anime_token"); e == nil {
			raw = c.Value
		}
		if raw == "" {
			raw = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		t, e := jwt.ParseWithClaims(raw, &claims{}, func(t *jwt.Token) (any, error) { return []byte(s.cfg.JWTSecret), nil })
		if e != nil || !t.Valid {
			write(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		cl, ok := t.Claims.(*claims)
		if !ok {
			write(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, cl.UserID)))
	})
}
func userID(r *http.Request) int64 { id, _ := r.Context().Value(userKey).(int64); return id }
func (s *Server) issue(w http.ResponseWriter, id int64) {
	tok, e := s.token(id)
	if e != nil {
		write(w, 500, map[string]string{"error": "token error"})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "anime_token", Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 604800})
	write(w, 200, map[string]any{"token": tok, "user_id": id})
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Username, Password string }
	if decode(r, &in) != nil || len(in.Password) < 8 || !strings.Contains(in.Email, "@") || len(in.Username) < 2 {
		write(w, 400, map[string]string{"error": "invalid input; password must be at least 8 characters"})
		return
	}
	h, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if e != nil {
		write(w, 500, nil)
		return
	}
	var id int64
	e = s.db.QueryRow(r.Context(), `INSERT INTO users(email,username,password_hash) VALUES($1,$2,$3) RETURNING id`, strings.ToLower(in.Email), in.Username, string(h)).Scan(&id)
	if e != nil {
		write(w, 409, map[string]string{"error": "email or username already exists"})
		return
	}
	s.issue(w, id)
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if decode(r, &in) != nil {
		write(w, 400, nil)
		return
	}
	var id int64
	var hash string
	e := s.db.QueryRow(r.Context(), `SELECT id,password_hash FROM users WHERE email=$1`, strings.ToLower(in.Email)).Scan(&id, &hash)
	if e != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		write(w, 401, map[string]string{"error": "invalid credentials"})
		return
	}
	s.issue(w, id)
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	var out map[string]any
	var id int64
	var email, name string
	var avatar *string
	var premium bool
	e := s.db.QueryRow(r.Context(), `SELECT u.id,u.email,u.username,u.avatar_url,COALESCE(sub.expires_at>now(),false) FROM users u LEFT JOIN subscriptions sub ON sub.user_id=u.id WHERE u.id=$1`, userID(r)).Scan(&id, &email, &name, &avatar, &premium)
	if e != nil {
		write(w, 404, nil)
		return
	}
	out = map[string]any{"id": id, "email": email, "username": name, "avatar_url": avatar, "is_premium": premium}
	write(w, 200, out)
}
func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	var id int64
	var email, username string
	var avatar *string
	var premium bool
	var expires *time.Time
	err := s.db.QueryRow(r.Context(), `SELECT u.id,u.email,u.username,u.avatar_url,COALESCE(sub.status='active' AND sub.expires_at>now(),false),sub.expires_at FROM users u LEFT JOIN subscriptions sub ON sub.user_id=u.id WHERE u.id=$1`, userID(r)).Scan(&id, &email, &username, &avatar, &premium, &expires)
	if err != nil {
		write(w, 404, map[string]string{"error": "profile not found"})
		return
	}
	write(w, 200, map[string]any{"user": map[string]any{"id": id, "email": email, "username": username, "avatar_url": avatar}, "is_premium": premium, "subscription_expires_at": expires})
}
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT wp.episode_id,wp.variant_id,wp.position_sec,wp.updated_at,e.number episode_number,e.name episode_name,t.slug title_slug,t.title title,v.kind,st.name studio FROM watch_progress wp JOIN episodes e ON e.id=wp.episode_id JOIN titles t ON t.id=e.title_id JOIN episode_variants v ON v.id=wp.variant_id JOIN studios st ON st.id=v.studio_id WHERE wp.user_id=$1 ORDER BY wp.updated_at DESC LIMIT 100`, userID(r))
	if err != nil {
		write(w, 500, map[string]string{"error": "history query failed"})
		return
	}
	write(w, 200, rowsMaps(rows))
}
func (s *Server) catalogOptions(w http.ResponseWriter, r *http.Request) {
	genres, err := s.db.Query(r.Context(), `SELECT slug,name FROM genres ORDER BY name`)
	if err != nil {
		write(w, 500, nil)
		return
	}
	defer genres.Close()
	studios, err := s.db.Query(r.Context(), `SELECT slug,name FROM studios ORDER BY name`)
	if err != nil {
		write(w, 500, nil)
		return
	}
	defer studios.Close()
	var minYear, maxYear int
	_ = s.db.QueryRow(r.Context(), `SELECT COALESCE(min(year),2000),COALESCE(max(year),EXTRACT(YEAR FROM now())::int) FROM titles`).Scan(&minYear, &maxYear)
	write(w, 200, map[string]any{"genres": rowsMaps(genres), "studios": rowsMaps(studios), "min_year": minYear, "max_year": maxYear})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	featured, _ := s.db.Query(ctx, `SELECT id,slug,title,description,poster_url,format,status,year,rating,views_count FROM titles WHERE is_featured ORDER BY rating DESC`)
	defer featured.Close()
	f := rowsMaps(featured)
	popularRows, _ := s.db.Query(ctx, `SELECT id,slug,title,poster_url,format,status,year,rating,views_count FROM titles ORDER BY views_count DESC LIMIT 8`)
	defer popularRows.Close()
	p := rowsMaps(popularRows)
	updates, _ := s.db.Query(ctx, `SELECT t.slug,t.title,e.number,e.name,v.kind,st.name studio,v.hls_manifest_url,v.published_at FROM episode_variants v JOIN episodes e ON e.id=v.episode_id JOIN titles t ON t.id=e.title_id JOIN studios st ON st.id=v.studio_id ORDER BY v.published_at DESC LIMIT 20`)
	defer updates.Close()
	u := rowsMaps(updates)
	comments, _ := s.db.Query(ctx, `SELECT c.id,c.body,c.created_at,u.username,t.slug,t.title FROM comments c JOIN users u ON u.id=c.user_id JOIN titles t ON t.id=c.title_id ORDER BY c.created_at DESC LIMIT 12`)
	defer comments.Close()
	write(w, 200, map[string]any{"slider": f, "popular": p, "updates": u, "comments": rowsMaps(comments)})
}
func rowsMaps(rows pgx.Rows) []map[string]any {
	defer rows.Close()
	out := []map[string]any{}
	fds := rows.FieldDescriptions()
	for rows.Next() {
		vals, e := rows.Values()
		if e != nil {
			continue
		}
		m := map[string]any{}
		for i, v := range vals {
			m[string(fds[i].Name)] = v
		}
		out = append(out, m)
	}
	return out
}
func (s *Server) titles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sortKey := q.Get("sort")
	sortSQL := map[string]string{"views": "t.views_count DESC", "title": "t.title ASC", "date": "t.created_at DESC", "rating": "t.rating DESC", "comments": "comment_count DESC"}[sortKey]
	if sortSQL == "" {
		sortSQL = "t.views_count DESC"
	}
	args := []any{}
	where := []string{"TRUE"}
	add := func(sql string, v any) {
		if v != nil {
			args = append(args, v)
			where = append(where, fmt.Sprintf(sql, len(args)))
		}
	}
	if v := q.Get("format"); v != "" {
		add("t.format=$%d", v)
	}
	if v := q.Get("status"); v != "" {
		add("t.status=$%d", v)
	}
	if v := q.Get("genre"); v != "" {
		add("EXISTS(SELECT 1 FROM title_genres tg JOIN genres g ON g.id=tg.genre_id WHERE tg.title_id=t.id AND g.slug=$%d)", v)
	}
	if v := q.Get("studio"); v != "" {
		add("EXISTS(SELECT 1 FROM episodes e JOIN episode_variants ev ON ev.episode_id=e.id JOIN studios st ON st.id=ev.studio_id WHERE e.title_id=t.id AND st.slug=$%d)", v)
	}
	if v := q.Get("kind"); v != "" {
		add("EXISTS(SELECT 1 FROM episodes e JOIN episode_variants ev ON ev.episode_id=e.id WHERE e.title_id=t.id AND ev.kind=$%d)", v)
	}
	if v := q.Get("year_from"); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			add("t.year >= $%d", n)
		}
	}
	if v := q.Get("year_to"); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			add("t.year <= $%d", n)
		}
	}
	if v := q.Get("year"); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			add("t.year=$%d", n)
		}
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		args = append(args, "%"+v+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(t.title ILIKE $%d OR t.description ILIKE $%d)", n, n))
	}
	base := ` FROM titles t WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRow(r.Context(), `SELECT count(*)`+base, args...).Scan(&total); err != nil {
		write(w, 500, map[string]string{"error": "count failed"})
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size < 1 || size > 60 {
		size = 24
	}
	args = append(args, size)
	limitArg := len(args)
	args = append(args, (page-1)*size)
	offsetArg := len(args)
	sql := `SELECT t.id,t.slug,t.title,t.description,t.poster_url,t.format,t.status,t.country,t.year,t.rating,t.views_count,(SELECT count(*) FROM comments c WHERE c.title_id=t.id) comment_count` + base + ` ORDER BY ` + sortSQL + fmt.Sprintf(" LIMIT $%d OFFSET $%d", limitArg, offsetArg)
	rows, e := s.db.Query(r.Context(), sql, args...)
	if e != nil {
		write(w, 500, map[string]string{"error": "query failed"})
		return
	}
	write(w, 200, map[string]any{"items": rowsMaps(rows), "total": total, "page": page, "page_size": size, "pages": (total + size - 1) / size})
}
func (s *Server) randomTitle(w http.ResponseWriter, r *http.Request) {
	var slug string
	e := s.db.QueryRow(r.Context(), `SELECT slug FROM titles ORDER BY random() LIMIT 1`).Scan(&slug)
	if e != nil {
		write(w, 404, nil)
		return
	}
	write(w, 200, map[string]string{"slug": slug})
}
func (s *Server) title(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	var t map[string]any
	rows, e := s.db.Query(r.Context(), `SELECT id,slug,title,description,poster_url,banner_url,format,status,country,year,rating,views_count FROM titles WHERE slug=$1`, slug)
	if e != nil {
		write(w, 500, nil)
		return
	}
	a := rowsMaps(rows)
	if len(a) == 0 {
		write(w, 404, map[string]string{"error": "not found"})
		return
	}
	t = a[0]
	eps, _ := s.db.Query(r.Context(), `SELECT e.id episode_id,e.number,e.name episode_name,v.id variant_id,v.kind,v.hls_manifest_url,v.intro_start_sec,v.intro_end_sec,v.outro_start_sec,v.published_at,st.name studio FROM episodes e JOIN episode_variants v ON v.episode_id=e.id JOIN studios st ON st.id=v.studio_id WHERE e.title_id=$1 ORDER BY e.number,v.kind`, t["id"])
	defer eps.Close()
	genres, _ := s.db.Query(r.Context(), `SELECT g.slug,g.name FROM genres g JOIN title_genres tg ON tg.genre_id=g.id WHERE tg.title_id=$1`, t["id"])
	defer genres.Close()
	comments, _ := s.db.Query(r.Context(), `SELECT c.id,c.body,c.created_at,u.username FROM comments c JOIN users u ON u.id=c.user_id WHERE c.title_id=$1 ORDER BY c.created_at DESC LIMIT 100`, t["id"])
	defer comments.Close()
	write(w, 200, map[string]any{"title": t, "episodes": rowsMaps(eps), "genres": rowsMaps(genres), "comments": rowsMaps(comments)})
}
func (s *Server) addComment(w http.ResponseWriter, r *http.Request) {
	var in struct{ Body string }
	if decode(r, &in) != nil || strings.TrimSpace(in.Body) == "" || len(in.Body) > 2000 {
		write(w, 400, nil)
		return
	}
	_, e := s.db.Exec(r.Context(), `INSERT INTO comments(title_id,user_id,body) SELECT id,$2,$3 FROM titles WHERE slug=$1`, chi.URLParam(r, "slug"), userID(r), strings.TrimSpace(in.Body))
	if e != nil {
		write(w, 404, map[string]string{"error": "title not found"})
		return
	}
	write(w, 201, map[string]bool{"ok": true})
}
func (s *Server) saveProgress(w http.ResponseWriter, r *http.Request) {
	var in struct {
		EpisodeID   int64   `json:"episode_id"`
		VariantID   int64   `json:"variant_id"`
		PositionSec float64 `json:"position_sec"`
	}
	if decode(r, &in) != nil || in.EpisodeID < 1 || in.VariantID < 1 || in.PositionSec < 0 {
		write(w, 400, nil)
		return
	}
	_, e := s.db.Exec(r.Context(), `INSERT INTO watch_progress(user_id,episode_id,variant_id,position_sec) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,episode_id) DO UPDATE SET variant_id=EXCLUDED.variant_id,position_sec=EXCLUDED.position_sec,updated_at=now()`, userID(r), in.EpisodeID, in.VariantID, in.PositionSec)
	if e != nil {
		write(w, 400, map[string]string{"error": "invalid progress"})
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}
func (s *Server) getProgress(w http.ResponseWriter, r *http.Request) {
	id, e := strconv.ParseInt(chi.URLParam(r, "episodeID"), 10, 64)
	if e != nil {
		write(w, 400, nil)
		return
	}
	var pos float64
	e = s.db.QueryRow(r.Context(), `SELECT position_sec FROM watch_progress WHERE user_id=$1 AND episode_id=$2`, userID(r), id).Scan(&pos)
	if errors.Is(e, pgx.ErrNoRows) {
		pos = 0
	} else if e != nil {
		write(w, 500, nil)
		return
	}
	write(w, 200, map[string]float64{"position_sec": pos})
}

// providerWebhook is a provider-neutral HMAC verification scaffold. Configure WEBHOOK_SECRET
// with the payment provider secret and adapt the payload mapping to that provider's event schema.
func (s *Server) providerWebhook(w http.ResponseWriter, r *http.Request) {
	if s.cfg.WebhookSecret == "" {
		write(w, 503, map[string]string{"error": "webhook provider is not configured"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		write(w, 400, nil)
		return
	}
	provided := strings.TrimPrefix(r.Header.Get("X-Provider-Signature"), "sha256=")
	mac := hmac.New(sha256.New, []byte(s.cfg.WebhookSecret))
	_, _ = mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	got, err := hex.DecodeString(provided)
	if err != nil || !hmac.Equal([]byte(want), []byte(hex.EncodeToString(got))) {
		write(w, 401, map[string]string{"error": "invalid signature"})
		return
	}
	// Signature is verified; provider-specific event handling is intentionally not guessed.
	write(w, 202, map[string]bool{"signature_valid": true, "processed": false})
}

func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PaymentID string `json:"payment_id"`
		UserID    int64  `json:"user_id"`
		Days      int    `json:"days"`
		Amount    int    `json:"amount_rub"`
	}
	if decode(r, &in) != nil || in.PaymentID == "" || in.UserID < 1 || in.Days < 1 || in.Days > 3650 {
		write(w, 400, nil)
		return
	}
	tx, e := s.db.Begin(r.Context())
	if e != nil {
		write(w, 500, nil)
		return
	}
	defer tx.Rollback(r.Context())
	tag, e := tx.Exec(r.Context(), `INSERT INTO payments(payment_id,user_id,amount_rub,days) VALUES($1,$2,$3,$4) ON CONFLICT(payment_id) DO NOTHING`, in.PaymentID, in.UserID, in.Amount, in.Days)
	if e != nil {
		write(w, 400, nil)
		return
	}
	if tag.RowsAffected() > 0 {
		_, e = tx.Exec(r.Context(), `INSERT INTO subscriptions(user_id,status,expires_at) VALUES($1,'active',now()+($2||' days')::interval) ON CONFLICT(user_id) DO UPDATE SET status='active',expires_at=GREATEST(COALESCE(subscriptions.expires_at,now()),now())+($2||' days')::interval,updated_at=now()`, in.UserID, in.Days)
		if e != nil {
			write(w, 400, nil)
			return
		}
	}
	if e = tx.Commit(r.Context()); e != nil {
		write(w, 500, nil)
		return
	}
	write(w, 200, map[string]bool{"ok": true, "applied": tag.RowsAffected() > 0})
}
