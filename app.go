package gosta

import (
	"net/http"
	"os"
	"sync"
)

// App is the application + service container + router.
type App struct {
	Router    *Router
	Config    *Config
	DB        *Database
	Cache     *Cache
	Sessions  *SessionStore
	Events    *EventDispatcher
	Queue     *Queue
	Scheduler *Scheduler
	Gate      *Gate

	container *Container
	mailerMu  sync.RWMutex
	mailer    Mailer

	Views  string
	Public string
	AppKey string
	Debug  bool
	Name   string
}

// NewApp constructs an app, loading `.env` + `.env.local`.
func NewApp() *App {
	cfg := NewConfig()
	_ = cfg.LoadEnvFile(".env")
	_ = cfg.LoadEnvFile(".env.local")

	appKey := cfg.GetOr("APP_KEY", GenerateAppKey())
	debug := cfg.GetBool("APP_DEBUG", true)
	name := cfg.GetOr("APP_NAME", "Gosta")

	var db *Database
	if cfg.GetOr("DB_CONNECTION", "json") == "memory" {
		db = NewMemoryDatabase()
	} else {
		db = NewJSONDatabase(cfg.GetOr("DB_DATABASE", "database/database.json"))
	}

	a := &App{
		Router:    NewRouter(),
		Config:    cfg,
		DB:        db,
		Cache:     NewCache(),
		Sessions:  NewSessionStore(),
		Events:    NewEventDispatcher(),
		Queue:     NewQueue(true),
		Scheduler: NewScheduler(),
		Gate:      NewGate(),
		container: NewContainer(),
		mailer:    &LogMailer{},
		Views:     cfg.GetOr("VIEWS_PATH", "resources/views"),
		Public:    cfg.GetOr("PUBLIC_PATH", "public"),
		AppKey:    appKey,
		Debug:     debug,
		Name:      name,
	}
	SetGlobalDB(db)
	a.container.Instance("app", a)
	return a
}

// Routes registers routes.
func (a *App) Routes(fn func(*Router)) *App { fn(a.Router); return a }

// UseMiddleware adds global middleware.
func (a *App) UseMiddleware(mw Middleware) *App { a.Router.UseMiddleware(mw); return a }

// SetDB sets the database.
func (a *App) SetDB(db *Database) *App { a.DB = db; SetGlobalDB(db); return a }

// SetMailer sets the mailer.
func (a *App) SetMailer(m Mailer) { a.mailerMu.Lock(); a.mailer = m; a.mailerMu.Unlock() }

// Mailer returns the mailer.
func (a *App) Mailer() Mailer { a.mailerMu.RLock(); defer a.mailerMu.RUnlock(); return a.mailer }

// Bind registers a service factory.
func (a *App) Bind(name string, factory func(*Container) any) { a.container.Bind(name, factory) }

// Singleton registers a singleton service.
func (a *App) Singleton(name string, factory func(*Container) any) {
	a.container.Singleton(name, factory)
}

// Make resolves a service.
func (a *App) Make(name string) any { return a.container.Make(name) }

// Dispatch dispatches an event.
func (a *App) DispatchEvent(name string, payload any) int { return a.Events.Dispatch(name, payload) }

// DispatchJob dispatches a job.
func (a *App) DispatchJob(j Job) { a.Queue.Dispatch(j) }

// ServeHTTP implements http.Handler (router + static).
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// serve static from Public when no route matches a file
	a.Router.ServeHTTP(w, r)
}

// Run starts the HTTP server.
func (a *App) Run(addr string) error {
	return http.ListenAndServe(addr, a)
}

// Listen serves on port.
func (a *App) Listen(port int) error {
	host := a.Config.GetOr("HOST", "0.0.0.0")
	addr := host + ":" + itoa(port)
	return a.Run(addr)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Static serves files from a directory.
func Static(dir string) Middleware {
	fs := http.FileServer(http.Dir(dir))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// only serve existing files; else next
			full := dir + r.URL.Path
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				fs.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
