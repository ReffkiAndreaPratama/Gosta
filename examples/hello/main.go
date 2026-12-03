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
			gosta.JSON(w, 200, map[string]any{"id": gosta.Param(req, "id"), "name": "Gosta"})
		})

		r.Group("/api", func(g *gosta.Router) {
			g.Get("/ping", func(w http.ResponseWriter, req *http.Request) {
				gosta.JSON(w, 200, map[string]any{"pong": true})
			})
		})
	})
	app.UseMiddleware(gosta.Recover())
	app.UseMiddleware(gosta.LogRequests())
	app.Listen(8000)
}
