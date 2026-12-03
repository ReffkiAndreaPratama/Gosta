package gosta

import (
	"net/http"
	"testing"
	"time"
)

func newTestApp() *App {
	app := NewApp()
	app.SetDB(NewMemoryDatabase())
	return app
}

func TestRoutePatternMatching(t *testing.T) {
	if p, ok := matchPattern("/users/{id}", "/users/42"); !ok || p["id"] != "42" {
		t.Fatalf("param match failed: %v %v", p, ok)
	}
	if _, ok := matchPattern("/users/{id}", "/users/42/posts"); ok {
		t.Fatal("should not match extra seg")
	}
	if _, ok := matchPattern("/users/*", "/users/42/posts"); !ok {
		t.Fatal("wildcard")
	}
	if p, _ := matchPattern("/files/{path*}", "/files/a/b/c"); p["path"] != "a/b/c" {
		t.Fatalf("wildcard named: %v", p)
	}
	if _, ok := matchPattern("/page/{n?}", "/page"); !ok {
		t.Fatal("optional no value")
	}
	if p, _ := matchPattern("/page/{n?}", "/page/3"); p["n"] != "3" {
		t.Fatalf("optional value: %v", p)
	}
}

func TestAppRoutesAndMiddleware(t *testing.T) {
	app := newTestApp()
	app.Routes(func(r *Router) {
		r.Get("/", func(w http.ResponseWriter, req *http.Request) { HTML(w, 200, "<h1>hi</h1>") }).Named("home")
		r.Get("/users/{id}", func(w http.ResponseWriter, req *http.Request) { JSON(w, 200, map[string]any{"id": Param(req, "id")}) })
		r.Group("/api", func(g *Router) {
			g.Get("/ping", func(w http.ResponseWriter, req *http.Request) { JSON(w, 200, map[string]any{"pong": true}) })
		})
	})
	tc := NewTestCase(app, t)
	tc.Get("/").AssertOK().AssertSee("hi")
	tc.Get("/users/7").AssertOK().AssertJSON("id", "7")
	tc.Get("/api/ping").AssertOK().AssertJSON("pong", true)
	tc.Get("/nope").AssertStatus(404)
	tc.Post("/", nil).AssertStatus(405)
}

func TestPostJSONAndValidation(t *testing.T) {
	app := newTestApp()
	app.Routes(func(r *Router) {
		r.Post("/users", func(w http.ResponseWriter, req *http.Request) {
			var m map[string]string
			_ = JSONBody(req, &m)
			errs := Validate(m, map[string]string{"name": "required|min:2", "email": "required|email"})
			if !errs.IsEmpty() {
				JSON(w, 422, map[string]any{"message": "invalid", "errors": errs.Errors})
				return
			}
			JSON(w, 201, m)
		})
	})
	tc := NewTestCase(app, t)
	tc.PostJSON("/users", map[string]any{"name": "Al", "email": "a@b.com"}).AssertStatus(201)
	tc.PostJSON("/users", map[string]any{"name": "A", "email": "nope"}).AssertStatus(422)
}

// ----- ORM -----

type testUser struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func TestORMCRUD(t *testing.T) {
	db := NewMemoryDatabase()
	SetGlobalDB(db)
	Schema{}.Create(db, "users", func(tb *Blueprint) { tb.ID(); tb.String("name"); tb.String("email"); tb.Timestamps() })

	id := db.Insert("users", Row{"name": "Alice", "email": "a@x.com"})
	row, ok := db.Table("users").Where("id", id).First()
	if !ok || row["name"] != "Alice" {
		t.Fatalf("find: %v", row)
	}
	if db.Table("users").Count() != 1 {
		t.Fatal("count")
	}
	if db.Table("users").Where("name", "Alice").Count() != 1 {
		t.Fatal("where")
	}
	db.UpdateWhere("users", "id", id, Row{"name": "Alicia"})
	if r, _ := db.Table("users").Find(id); r["name"] != "Alicia" {
		t.Fatalf("update: %v", r)
	}
	// query builder
	if db.Table("users").Where("email", "a@x.com").Where("name", "Alicia").Count() != 1 {
		t.Fatal("and where")
	}
	if db.Table("users").WhereLike("name", "Alic%").Count() != 1 {
		t.Fatal("like")
	}
	page := db.Table("users").Paginate(15, 1)
	if page.Total != 1 || len(page.Data) != 1 {
		t.Fatalf("paginate: %+v", page)
	}
	db.DeleteWhere("users", "id", id)
	if db.Table("users").Count() != 0 {
		t.Fatal("delete")
	}
}

func TestMigrations(t *testing.T) {
	db := NewMemoryDatabase()
	m := NewMigrator(db)
	m.Register(NewMigration("2024_01_01_create_users", func(d *Database) {
		Schema{}.Create(d, "users", func(tb *Blueprint) { tb.ID(); tb.String("name") })
	}, func(d *Database) { Schema{}.Drop(d, "users") }))
	ran := m.Migrate()
	if len(ran) != 1 {
		t.Fatal("migrate")
	}
	if !db.HasTable("users") {
		t.Fatal("table")
	}
	if len(m.Applied()) != 1 {
		t.Fatal("applied")
	}
	if len(m.Pending()) != 0 {
		t.Fatal("pending")
	}
	rolled := m.Rollback()
	if len(rolled) != 1 || db.HasTable("users") {
		t.Fatal("rollback")
	}
}

// ----- view -----

func TestBladeRendering(t *testing.T) {
	data := Scope{"name": "World", "items": []any{"a", "b", "c"}}
	if RenderString("Hello {{ name }}!", data, "") != "Hello World!" {
		t.Fatal("interpolate")
	}
	if RenderString("@if(name == \"World\")Y@else N@endif", data, "") != "Y" {
		t.Fatalf("if: %s", RenderString("@if(name == \"World\")Y@else N@endif", data, ""))
	}
	if RenderString("@foreach(items as item){{ item }}@endforeach", data, "") != "abc" {
		t.Fatalf("foreach: %s", RenderString("@foreach(items as item){{ item }}@endforeach", data, ""))
	}
	if RenderString("{{ name }}", Scope{"name": "<b>"}, "") != "&lt;b&gt;" {
		t.Fatal("escape")
	}
	if RenderString("{!! name !!}", Scope{"name": "<b>"}, "") != "<b>" {
		t.Fatal("raw")
	}
}

// ----- hashing / auth -----

func TestPasswordHashing(t *testing.T) {
	hash := HashPassword("secret")
	if !VerifyPassword("secret", hash) {
		t.Fatal("verify")
	}
	if VerifyPassword("wrong", hash) {
		t.Fatal("should not verify")
	}
}

func TestAuthAndRoles(t *testing.T) {
	app := newTestApp()
	req, _ := http.NewRequest("GET", "/", nil)
	sid := "sid"
	app.Sessions.Touch(sid)
	app.Sessions.Put(sid, SessionCookie, sid) // not used; session id from ctx
	// simulate session id via header
	req.Header.Set("X-Session-ID", sid)
	app.Sessions.Put(sid, AuthSessionKey, "1")
	app.Sessions.Put(sid, AuthRolesKey, []string{"admin"})
	if !AuthCheck(app, req) {
		t.Fatal("auth check")
	}
	if !AuthIsAdmin(app, req) {
		t.Fatal("admin")
	}
	if !Can(app, req, "anything", nil) { // admin implies all permissions
		t.Fatal("admin can")
	}
	app.Gate.Define("update-post", func(ctx AuthContext, args any) bool { return ctx.HasPermission("posts.update") || ctx.HasRole("admin") })
	if !Can(app, req, "update-post", nil) {
		t.Fatal("gate")
	}
}

func TestPasswordReset(t *testing.T) {
	db := NewMemoryDatabase()
	token := CreateResetToken(db, "a@b.com")
	if !VerifyResetToken(db, "a@b.com", token) {
		t.Fatal("verify reset token")
	}
	if VerifyResetToken(db, "a@b.com", "wrong") {
		t.Fatal("wrong token")
	}
	called := false
	err := ResetPassword(db, "a@b.com", token, "newsecret", func(email, password string) error { called = true; return nil })
	if err != nil || !called {
		t.Fatalf("reset: %v", err)
	}
	if VerifyResetToken(db, "a@b.com", token) {
		t.Fatal("token consumed")
	}
}

func TestEmailVerification(t *testing.T) {
	db := NewMemoryDatabase()
	token := CreateVerification(db, "a@b.com")
	if !VerifyEmail(db, "a@b.com", token) {
		t.Fatal("verify email")
	}
	if VerifyEmail(db, "a@b.com", token) {
		t.Fatal("consumed")
	}
}

// ----- events / queue / cache -----

func TestEventsAndCache(t *testing.T) {
	app := newTestApp()
	count := 0
	app.Events.Listen("user.created", func(payload any) { count++ })
	app.DispatchEvent("user.created", map[string]any{"id": 1})
	app.DispatchEvent("user.created", map[string]any{"id": 2})
	if count != 2 {
		t.Fatal("events")
	}
	app.Cache.Put("k", "v", 60)
	if app.Cache.GetOr("k", "") != "v" {
		t.Fatal("cache")
	}
	if app.Cache.Remember("k2", 60, func() string { return "computed" }) != "computed" {
		t.Fatal("remember")
	}
}

func TestQueueSync(t *testing.T) {
	app := newTestApp()
	ran := 0
	app.DispatchJob(FuncJob{Name: "x", Fn: func() { ran++ }})
	if ran != 1 {
		t.Fatal("queue sync")
	}
}

func TestQueueAsync(t *testing.T) {
	q := NewQueue(false)
	ran := 0
	q.Dispatch(FuncJob{Name: "x", Fn: func() { ran++ }})
	if ran != 0 || q.Size() != 1 {
		t.Fatal("queued")
	}
	if q.Work() != 1 || ran != 1 {
		t.Fatal("work")
	}
}

// ----- notifications -----

type testNotif struct{}

func (testNotif) Channels() []string          { return []string{"database"} }
func (testNotif) ToMail(n Notifiable) Mail    { return Mail{Subject: "hi"} }
func (testNotif) ToDatabase(n Notifiable) any { return map[string]any{"msg": "welcome"} }
func (testNotif) Name() string                { return "welcome" }

type testNotifiable struct{}

func (testNotifiable) NotifiableID() string { return "1" }
func (testNotifiable) RouteEmail() string   { return "a@b.com" }

func TestNotifications(t *testing.T) {
	db := NewMemoryDatabase()
	if err := SendNotification(db, NullMailer{}, testNotifiable{}, testNotif{}); err != nil {
		t.Fatal(err)
	}
	if UnreadCount(db, "1") != 1 {
		t.Fatal("unread")
	}
}

// ----- scheduler -----

func TestSchedulerCron(t *testing.T) {
	// every minute matches
	c := ParseCron("* * * * *")
	if !c.Matches(time.Now()) {
		t.Fatal("every minute")
	}
	c2 := ParseCron("0 0 * * *")
	// construct midnight
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if !c2.Matches(now) {
		t.Fatal("midnight")
	}
	if c2.Matches(time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)) {
		t.Fatal("not midnight")
	}
	// */5
	c3 := ParseCron("*/5 * * * *")
	if !c3.Matches(time.Date(2026, 1, 1, 1, 10, 0, 0, time.UTC)) {
		t.Fatal("*/5")
	}
}

// ----- service container -----

func TestServiceContainer(t *testing.T) {
	app := newTestApp()
	app.Bind("greeting", func(c *Container) any { return "hello" })
	if app.Make("greeting") != "hello" {
		t.Fatal("bind")
	}
	app.Singleton("n", func(c *Container) any { return 42 })
	if app.Make("n") != 42 {
		t.Fatal("singleton")
	}
}

// ----- CSRF -----

func TestCSRF(t *testing.T) {
	app := newTestApp()
	req, _ := http.NewRequest("POST", "/", nil)
	req.Header.Set("X-Session-ID", "sid")
	app.Sessions.Touch("sid")
	tok := CSRFToken(app, req)
	// no token provided -> false
	if VerifyCSRF(app, req) {
		t.Fatal("csrf should fail without token")
	}
	req.Header.Set("X-CSRF-TOKEN", tok)
	if !VerifyCSRF(app, req) {
		t.Fatal("csrf should pass with token")
	}
}

func TestBladeFor(t *testing.T) {
	out := RenderString("@for(i=0; i<3; i++){{ i }}@endfor", Scope{}, "")
	if out != "012" {
		t.Fatalf("@for: %q", out)
	}
	out = RenderString("@for(i=1; i<=3; i++){{ i }}@endfor", Scope{}, "")
	if out != "123" {
		t.Fatalf("@for <=: %q", out)
	}
}

func TestRelations(t *testing.T) {
	db := NewMemoryDatabase()
	db.CreateTable("users")
	db.CreateTable("posts")
	db.CreateTable("post_user")
	uid := db.Insert("users", Row{"name": "A"})
	db.Insert("posts", Row{"user_id": uid, "title": "t"})
	posts := HasMany(db, "posts", "user_id", uid)
	if len(posts) != 1 {
		t.Fatal("hasMany")
	}
	if _, ok := HasOne(db, "posts", "user_id", uid); !ok {
		t.Fatal("hasOne")
	}
	post, _ := db.Table("posts").First()
	if _, ok := BelongsTo(db, "users", "id", post, "user_id"); !ok {
		t.Fatal("belongsTo")
	}
	// belongsToMany
	pid := post["id"]
	db.Insert("post_user", Row{"user_id": uid, "post_id": pid})
	related := BelongsToMany(db, "posts", "post_user", "user_id", "post_id", uid)
	if len(related) != 1 {
		t.Fatal("belongsToMany")
	}
}

func TestValidateUniqueExists(t *testing.T) {
	db := NewMemoryDatabase()
	db.Insert("users", Row{"id": 1, "email": "a@b.com"})
	data := map[string]string{"email": "a@b.com"}
	errs := ValidateDB(db, data, map[string]string{"email": "required|email|unique:users,email"})
	if !errs.Has("email") {
		t.Fatal("unique should fail")
	}
	errs = ValidateDB(db, map[string]string{"email": "x@y.com"}, map[string]string{"email": "exists:users,email"})
	if !errs.Has("email") {
		t.Fatal("exists should fail")
	}
	errs = ValidateDB(db, map[string]string{"email": "a@b.com"}, map[string]string{"email": "exists:users,email"})
	if errs.Has("email") {
		t.Fatal("exists should pass")
	}
}
