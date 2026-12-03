# Gosta

**Gosta** is a Laravel-like web framework for **Go**. Familiar conventions, batteries included, standard library only — no external dependencies.

> Laravel's ergonomics, Go's simplicity, speed, and safety.

```go
package main

import (
    "net/http"

    gosta "github.com/ReffkiAndreaPratama/Gosta"
)

func main() {
    app := gosta.NewApp()
    app.Routes(func(r *gosta.Router) {
        r.Get("/", func(w http.ResponseWriter, req *http.Request) {
            gosta.HTML(w, 200, "<h1>Hello, Gosta!</h1>")
        }).Named("home")
        r.Get("/api/user/{id}", func(w http.ResponseWriter, req *http.Request) {
            gosta.JSON(w, 200, map[string]any{"id": gosta.Param(req, "id")})
        })
    })
    app.UseMiddleware(gosta.Recover())
    app.UseMiddleware(gosta.LogRequests())
    app.Listen(8000)
}
```

## Features

- **Routing** — GET/POST/PUT/PATCH/DELETE/OPTIONS, `{param}`, `{param?}`, wildcards `*`/`{*name}`/`{name*}`, groups + prefixes, named routes + `URLFor`, fallback, method spoofing (`_method`), 405, `Chain`.
- **Middleware** — `func(http.Handler) http.Handler`, global + per-route; built-ins `Recover`, `LogRequests`, `Cors`, `Throttle`, `Authenticate`, `RequireRole`, `RequirePermission`, `AuthorizeMiddleware`, `VerifyCsrfToken`, `StartSession`, `ForceHttps`, `TrimStrings`, `ConvertEmptyStringsToNull`, `Static`.
- **Service container** — `Bind`, `Singleton`, `Instance`, `Alias`, `Make`, `Bound`, `Forget`.
- **Configuration** — `.env` + `.env.local`, `Get/GetOr/GetBool/GetInt/Set/Has`, `Env`.
- **ORM** — `Model`, `BaseModel`, `Find`, `All`, `CreateModel`, `SaveModel`, `DeleteModel`, `FindModel`, `Find[T]`, **query builder** (`Where*`, `OrderBy`, `Limit/Offset`, `Paginate`, `Pluck`, `Sum/Avg`, `Distinct`, `Select`, `Update`, `Delete`, `ToSQL` (full `SELECT ... WHERE ... ORDER BY ... LIMIT/OFFSET`)), built-in **JSON document DB** + memory; **migrations** (`Schema`, `Blueprint`, `Migration`, `Migrator`, `Migrate`, `Rollback`, `Fresh`, `Applied`, `Pending`); **schema** (`ID`, `String`, `Text`, `Integer`, `Boolean`, `Timestamp`, `JSON`, `Timestamps`, `SoftDeletes`, `Nullable`, `Default`, `Unique`, `Index`, `CreateSQL`); **relations** (`HasMany`, `HasOne`, `BelongsTo`, `BelongsToMany`, `Attach`, `Detach`); **soft deletes** (`DeletedAt`, `DeleteModel`, `ForceDeleteModel`, `RestoreModel`); **seeding** (`Seeder`, `Seed`).
- **Blade-like templating** — `{{ expr }}` escaped, `{!! expr !!}` raw, `{{-- comments --}}`, `@if/@else/@endif`, `@unless`, `@isset`, `@empty`, `@foreach`, `@for`, `@while`, `@csrf`, `@json`, `@include`, `@extends`, `@section`, `@yield`, `@verbatim`, dot access, `??`, comparisons, `@json`.
- **Validation** — `required`, `nullable`, `string`, `numeric`, `integer`, `boolean`, `email`, `url`, `alpha`, `alpha_num`, `alpha_dash`, `min`, `max`, `between`, `in`, `not_in`, `confirmed`, `same`, `different`, `date`, `json`, `regex`, `starts_with`, `ends_with`, `uuid`, `required_if`, `unique`, `exists`, `ValidationErrors`, `ValidateDB`, `ValidateUnique`, `ValidateExists`.
- **Sessions** — memory + file, `Touch/Get/GetString/GetStrings/Put/Forget/Flush/Regenerate`, `StartSession`, `SessionID`.
- **CSRF** — `CSRFToken`, `CSRFInput`, `VerifyCSRF`, `_token`, `X-CSRF-TOKEN`, `X-XSRF-TOKEN`, `@csrf`, `VerifyCsrfToken`.
- **Auth** — `AuthCheck/AuthID/AuthGuest`, `AuthLogin/AuthLoginUser/AuthLoginWithRoles/AuthLogout`, `AuthAttempt`, remember-me, `Authenticatable`, `HashPassword/VerifyPassword`, `HashToken`, `RememberCookie/Recall`.
- **Authorization** — `AuthContext`, roles + permissions, wildcards, `Gate.Define/Allows/Denies/Any/None/Authorize`, `Policy`, `Can/Authorize`, `RequireRole/RequirePermission/AuthorizeMiddleware`, `admin` implies all.
- **Password reset** — `CreateResetToken`, `SendResetLink`, `VerifyResetToken`, `ResetPassword`, `password_resets`, TTL.
- **Email verification** — `MustVerifyEmail`, `CreateVerification`, `SendVerification`, `VerifyEmail`.
- **Hashing** — PBKDF2-HMAC-SHA256, SHA-256, HMAC-SHA256, `RandomToken/RandomNumeric/RandomBytes`, `GenerateAppKey`.
- **Events** — `Listen`, `Dispatch`, `Forget`, `HasListeners`.
- **Queues** — `Job`, `Dispatch`, `DispatchFn`, `Work`, `sync`/async, `Size`, `Flush`, `Failed`.
- **Cache** — `Put/Get/GetOr/Has/Forget/Flush/Remember/Forever`, `Increment/Decrement`, TTL, `TTLSeconds`.
- **Mail** — `Mail`, `Mailable`, `Mailer`, `LogMailer`, `NullMailer`, minimal SMTP, `SendMailable`, `WithSubject`.
- **Notifications** — `Notification`, `Notifiable`, `mail` + `database` channels, `UnreadNotifications`, `MarkNotificationRead`, `UnreadCount`.
- **Scheduler** — 5-field cron (`*`, `*/n`, `a-b`, `n`, lists), `EveryMinute`, `EveryFiveMinutes`, `Hourly`, `Daily`, `DailyAt`, `Weekly`, `Monthly`, `Run`, `RunDue`, `ParseCron`.
- **Logging** — `Debug/Info/Warn/Error`, `SetLogLevel`, `SetLogFile`.
- **API resources** — `JsonResource`, `ResourceCollection`, `DataResponse`, `ToResponse`.
- **Testing** — `TestCase`, `Get/Post/PostJSON/PutJSON/Delete`, `AssertOK/AssertStatus/AssertSee/AssertDontSee/AssertJSON/AssertRedirect/AssertHeader`, `httptest`.
- **Artisan-style CLI** (`gosta`) — see below.
- **Static files** — `Static(dir)`, `app.Public`.
- **Request helpers** — `Input`, `InputOr`, `AllInputs`, `JSONBody`, `RawBody`, `Param`, `Params`, `Cookie`, `BearerToken`, `IsAjax`, `WantsJSON`, `ClientIP`, `URLEncode`.

## CLI

```bash
gosta new myapp                 # scaffold an app
gosta serve --port 8000         # serve
gosta route:list                # list routes
gosta migrate                   # run migrations
gosta migrate:rollback
gosta migrate:fresh
gosta migrate:status
gosta db:seed
gosta make:controller Name      # make:model make:migration make:middleware
gosta make:command make:job make:event make:listener make:seeder make:mail
gosta make:notification make:view make:auth
gosta key:generate
gosta cache:clear
gosta view:clear
gosta queue:work
gosta schedule:run
gosta schedule:list
gosta version
gosta help
```

Inside an app, `go run . <command>` works if your `main` calls `gosta.RunCLIApp(app, os.Args[1:])`; the `gosta` binary provides `gosta.RunCLI()`.

## ORM example

```go
db := gosta.NewJSONDatabase("database/database.json") // or gosta.NewMemoryDatabase()
gosta.SetGlobalDB(db)

gosta.Schema{}.Create(db, "users", func(t *gosta.Blueprint) {
    t.ID(); t.String("name"); t.String("email").Unique(); t.Timestamps(); t.SoftDeletes()
})

id := db.Insert("users", gosta.Row{"name": "Alice", "email": "a@x.com"})
row, _ := db.Table("users").Where("id", id).First()
page := db.Table("users").Where("name", "Alice").Paginate(15, 1)

// migrations
m := gosta.NewMigrator(db)
m.Register(gosta.NewMigration("2024_01_01_create_users", func(d *gosta.Database){ /* up */ }, func(d *gosta.Database){ /* down */ }))
m.Migrate()
```

## Run

```bash
go run .                 # serve
go test ./...            # tests
go run ./examples/hello  # example
```

## License

MIT.
