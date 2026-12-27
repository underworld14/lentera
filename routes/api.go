package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/cliapi"
)

func API(route *routing.Router, cfg *config.Config) {
	cliUser := &cliapi.UserHandler{}
	cliChecks := &cliapi.ChecksHandler{}
	cliResults := &cliapi.ResultsHandler{}

	route.Prefix("/cli").Middleware(auth.Via(cliapi.User)).Group(func(route *routing.Router) {
		route.Get("/user", cliUser.Show).Name("cli.user.show")
		route.Get("/courses/{course}/lessons/{lesson}/checks", cliChecks.Show).Name("cli.checks.show")
		route.Post("/courses/{course}/lessons/{lesson}/results", cliResults.Store).Name("cli.results.store")
	})
}
