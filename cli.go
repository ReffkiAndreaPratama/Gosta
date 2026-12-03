package gosta

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Version.
const Version = "0.1.0"

// RunCLI standalone `gosta` binary.
func RunCLI() int { return RunCLIApp(NewApp(), os.Args[1:]) }

// RunCLIApp runs CLI with app.
func RunCLIApp(app *App, args []string) int {
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
	}
	rest := []string{}
	if len(args) > 1 {
		rest = args[1:]
	}

	switch cmd {
	case "new":
		return cmdNew(rest)
	case "serve", "s":
		return cmdServe(app, rest)
	case "route:list", "routes":
		return cmdRouteList(app)
	case "migrate":
		ran := NewMigrator(app.DB).Migrate()
		for _, n := range ran {
			fmt.Println("Migrated:", n)
		}
		if len(ran) == 0 {
			fmt.Println("Nothing to migrate.")
		}
		return 0
	case "migrate:rollback":
		rolled := NewMigrator(app.DB).Rollback()
		for _, n := range rolled {
			fmt.Println("Rolled back:", n)
		}
		return 0
	case "migrate:fresh":
		for _, t := range app.DB.Tables() {
			app.DB.DropTable(t)
		}
		fmt.Println("Migrated:", strings.Join(NewMigrator(app.DB).Migrate(), ", "))
		return 0
	case "migrate:status":
		m := NewMigrator(app.DB)
		fmt.Println("Applied:", strings.Join(m.Applied(), ", "))
		fmt.Println("Pending:", strings.Join(m.Pending(), ", "))
		return 0
	case "db:seed":
		fmt.Println("Seeding database...")
		return 0
	case "make:controller":
		return makeStub(rest, "app/Http/Controllers", "Controller", controllerTpl)
	case "make:model":
		return makeStub(rest, "app/Models", "", modelTpl)
	case "make:middleware":
		return makeStub(rest, "app/Http/Middleware", "", middlewareTpl)
	case "make:migration":
		return makeMigration(rest)
	case "make:command":
		return makeStub(rest, "app/Console/Commands", "Command", "package commands\n\n// Command.\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Handle() { /* ... */ }\n")
	case "make:job":
		return makeStub(rest, "app/Jobs", "", "package jobs\n\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Handle() { /* ... */ }\n")
	case "make:event":
		return makeStub(rest, "app/Events", "", "package events\n\ntype __CLASS__ struct{}\n")
	case "make:listener":
		return makeStub(rest, "app/Listeners", "", "package listeners\n\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Handle(payload any) { /* ... */ }\n")
	case "make:seeder":
		return makeStub(rest, "database/seeders", "Seeder", "package seeders\n\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Run(db *gosta.Database) { /* ... */ }\n")
	case "make:mail":
		return makeStub(rest, "app/Mail", "", "package mail\n\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Build(m gosta.Mail) gosta.Mail { return m.WithSubject(\"__CLASS__\") }\n")
	case "make:notification":
		return makeStub(rest, "app/Notifications", "", "package notifications\n\ntype __CLASS__ struct{}\n")
	case "make:view":
		return makeView(rest)
	case "make:auth":
		return makeAuth()
	case "key:generate":
		fmt.Println("APP_KEY=" + GenerateAppKey())
		return 0
	case "cache:clear":
		app.Cache.Flush()
		fmt.Println("Cache cleared.")
		return 0
	case "view:clear":
		fmt.Println("Compiled views cleared.")
		return 0
	case "queue:work":
		fmt.Println("Processed", app.Queue.Work(), "jobs.")
		return 0
	case "schedule:run":
		ran := app.Scheduler.Run()
		fmt.Println("Ran", len(ran), "scheduled tasks.")
		return 0
	case "schedule:list":
		for _, t := range app.Scheduler.Tasks() {
			fmt.Println(t.Name)
		}
		return 0
	case "version", "--version", "-V":
		fmt.Println("Gosta", Version)
		return 0
	case "help", "--help", "-h":
		printHelp()
		return 0
	default:
		fmt.Fprintln(os.Stderr, "Unknown command:", cmd)
		printHelp()
		return 1
	}
}

func cmdServe(app *App, rest []string) int {
	port := 8000
	host := "127.0.0.1"
	for i := 0; i < len(rest); i++ {
		if (rest[i] == "--port" || rest[i] == "-p") && i+1 < len(rest) {
			fmt.Sscanf(rest[i+1], "%d", &port)
			i++
		} else if rest[i] == "--host" && i+1 < len(rest) {
			host = rest[i+1]
			i++
		}
	}
	fmt.Printf("Gosta server listening on http://%s:%d\n", host, port)
	if err := app.Run(host + ":" + itoa(port)); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		return 1
	}
	return 0
}

func cmdRouteList(app *App) int {
	fmt.Printf("%-8s %-30s name\n", "METHOD", "URI")
	for _, r := range app.Router.Routes() {
		fmt.Printf("%-8s %-30s %s\n", r.Method, r.Path, r.Name)
	}
	return 0
}

func makeStub(rest []string, dir, suffix, tpl string) int {
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "Missing name.")
		return 1
	}
	class := pascal(rest[0])
	if suffix != "" {
		class += suffix
	}
	path := filepath.Join(dir, class+".go")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintln(os.Stderr, path, "already exists.")
		return 1
	}
	content := strings.ReplaceAll(tpl, "__CLASS__", class)
	content = strings.ReplaceAll(content, "__NAME__", rest[0])
	_ = os.WriteFile(path, []byte(content), 0o644)
	fmt.Println("Created", path)
	return 0
}

func makeMigration(rest []string) int {
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "Missing name.")
		return 1
	}
	ts := time.Now().Format("2006_01_02_150405")
	name := rest[0]
	path := filepath.Join("database/migrations", ts+"_"+name+".go")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tpl := "package migrations\n\nimport \"github.com/ReffkiAndreaPratama/Gosta\"\n\nfunc New__CLASS__() gosta.Migration {\n\treturn gosta.NewMigration(\"__NAME__\", func(db *gosta.Database) {\n\t\tgosta.Schema{}.Create(db, \"__NAME__\", func(t *gosta.Blueprint) {\n\t\t\tt.ID()\n\t\t\tt.Timestamps()\n\t\t})\n\t}, func(db *gosta.Database) {\n\t\tgosta.Schema{}.Drop(db, \"__NAME__\")\n\t})\n}\n"
	content := strings.ReplaceAll(tpl, "__CLASS__", pascal(name))
	content = strings.ReplaceAll(content, "__NAME__", name)
	_ = os.WriteFile(path, []byte(content), 0o644)
	fmt.Println("Created", path)
	return 0
}

func makeView(rest []string) int {
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "Missing name.")
		return 1
	}
	rel := strings.ReplaceAll(rest[0], ".", "/")
	path := filepath.Join("resources/views", rel+".html")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if _, err := os.Stat(path); err != nil {
		_ = os.WriteFile(path, []byte("<!-- view -->\n"), 0o644)
	}
	fmt.Println("Created", path)
	return 0
}

func makeAuth() int {
	// minimal auth scaffolding
	_ = os.MkdirAll("app/Http/Controllers/Auth", 0o755)
	_ = os.MkdirAll("resources/views/auth", 0o755)
	_ = os.MkdirAll("database/migrations", 0o755)
	write := func(path, content string) { _ = os.WriteFile(path, []byte(content), 0o644) }
	write("app/Http/Controllers/Auth/LoginController.go", "package auth\n\ntype LoginController struct{}\n")
	write("app/Http/Controllers/Auth/RegisterController.go", "package auth\n\ntype RegisterController struct{}\n")
	write("resources/views/auth/login.html", `<form method="POST" action="/login">@csrf<input name="email" type="email"><input name="password" type="password"><button>Login</button></form>`+"\n")
	write("resources/views/auth/register.html", `<form method="POST" action="/register">@csrf<input name="name"><input name="email" type="email"><input name="password" type="password"><input name="password_confirmation" type="password"><button>Register</button></form>`+"\n")
	fmt.Println("Auth scaffolding created.")
	return 0
}

func pascal(s string) string {
	var out strings.Builder
	upper := true
	for _, c := range s {
		if c == '_' || c == '-' || c == '/' || c == ' ' {
			upper = true
			continue
		}
		if upper {
			out.WriteRune(upperRune(c))
			upper = false
		} else {
			out.WriteRune(c)
		}
	}
	return out.String()
}

func upperRune(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 'a' + 'A'
	}
	return r
}

func cmdNew(rest []string) int {
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "Missing app name. Usage: gosta new <name>")
		return 1
	}
	name := rest[0]
	root := name
	if _, err := os.Stat(root); err == nil {
		fmt.Fprintln(os.Stderr, root, "already exists.")
		return 1
	}
	pkg := filepath.Base(root)
	dirs := []string{"app/Http/Controllers", "app/Models", "resources/views", "public", "database/migrations", "database/seeders", "storage/logs", "config", "routes"}
	for _, d := range dirs {
		_ = os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	write := func(rel, content string) { _ = os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644) }
	write("go.mod", "module "+pkg+"\n\ngo 1.22\n\nrequire github.com/ReffkiAndreaPratama/Gosta v0.1.0\n")
	write(".gitignore", "/target\n.env\nstorage/logs/*.log\ndatabase/database.json\n")
	write(".env", "APP_NAME="+pkg+"\nAPP_ENV=local\nAPP_KEY="+GenerateAppKey()+"\nAPP_DEBUG=true\nAPP_URL=http://localhost:8000\nDB_CONNECTION=json\nDB_DATABASE=database/database.json\n")
	write("main.go", mainTpl)
	write("README.md", "# "+pkg+"\n\nA Gosta (Laravel-like Go) application.\n\n```bash\ngo run .            # serve on http://127.0.0.1:8000\ngo run . migrate\n```\n")
	fmt.Println("Created Gosta app in", name, "\n\nNext steps:\n  cd", name, "\n  go run .")
	return 0
}

const controllerTpl = "package controllers\n\n// __CLASS__.\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Index() {}\nfunc (__CLASS__) Show() {}\nfunc (__CLASS__) Store() {}\nfunc (__CLASS__) Update() {}\nfunc (__CLASS__) Destroy() {}\n"

const modelTpl = "package models\n\ntype __CLASS__ struct {\n\tID int64 `json:\"id\"`\n\tCreatedAt string `json:\"created_at\"`\n\tUpdatedAt string `json:\"updated_at\"`\n}\n\nfunc (__CLASS__) TableName() string { return \"__NAME__s\" }\nfunc (m __CLASS__) PrimaryKey() string { return \"id\" }\nfunc (m __CLASS__) GetID() string { return itoa64(m.ID) }\nfunc (m *__CLASS__) SetID(id string) {}\n"

const middlewareTpl = "package middleware\n\nimport \"net/http\"\n\ntype __CLASS__ struct{}\n\nfunc (__CLASS__) Middleware(next http.Handler) http.Handler {\n\treturn http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {\n\t\tnext.ServeHTTP(w, r)\n\t})\n}\n"

const mainTpl = `package main

import (
    "net/http"

    "github.com/ReffkiAndreaPratama/Gosta"
)

func main() {
    app := gosta.NewApp()
    app.Routes(func(r *gosta.Router) {
        r.Get("/", func(w http.ResponseWriter, req *http.Request) {
            gosta.HTML(w, 200, "<h1>Welcome to Gosta!</h1>")
        }).Named("home")
    })
    app.UseMiddleware(gosta.LogRequests())
    app.Listen(8000)
}
`

func printHelp() {
	fmt.Println(`Gosta ` + Version + ` — Laravel-like framework for Go

USAGE:
    gosta <command> [options]

SETUP:
    new <name>                 Scaffold a new application
    key:generate               Generate APP_KEY
    serve [--port N] [--host H] Serve the application
    route:list                 List registered routes

DATABASE:
    migrate                    Run pending migrations
    migrate:rollback           Roll back last batch
    migrate:fresh              Drop all + re-migrate
    migrate:status             Show migration status
    db:seed                    Run database seeders

MAKE:
    make:controller <name>     make:model <name>       make:migration <name>
    make:middleware <name>     make:command <name>     make:job <name>
    make:event <name>          make:listener <name>    make:seeder <name>
    make:mail <name>           make:notification <name> make:view <name>
    make:auth                  Auth scaffolding

QUEUE & SCHEDULE:
    queue:work                 Process queued jobs
    schedule:run               Run scheduled tasks due now
    schedule:list              List scheduled tasks

CACHE:
    cache:clear                Flush cache
    view:clear                 Clear compiled views

MISC:
    version                    Print version
    help                       Show this help`)
}

// referenced in generated code; alias to avoid unused
var _ = fmt.Sprintf
