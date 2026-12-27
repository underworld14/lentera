package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/access"
	"app/handlers"
)

func Web(route *routing.Router, cfg *config.Config) {
	authHandler := handlers.NewAuthHandler()
	dashboardHandler := handlers.NewDashboardHandler()
	mediaHandler := handlers.NewMediaHandler()
	coursesHandler := handlers.NewCoursesHandler()
	pathsHandler := handlers.NewPathsHandler()
	followedPathHandler := handlers.NewFollowedPathHandler()
	lessonsHandler := handlers.NewLessonsHandler()
	quizAnswersHandler := handlers.NewQuizAnswersHandler()
	searchHandler := handlers.NewSearchHandler()
	settingsHandler := handlers.NewSettingsHandler()
	cliTokensHandler := handlers.NewCLITokensHandler()
	lessonCompletionHandler := handlers.NewLessonCompletionHandler()
	lessonSolutionHandler := handlers.NewLessonSolutionHandler()
	tutorAnswerHandler := handlers.NewTutorAnswerHandler()
	tutorChatHandler := handlers.NewTutorChatHandler()
	runsHandler := handlers.NewRunsHandler()
	runStopsHandler := handlers.NewRunStopsHandler()
	formatsHandler := handlers.NewFormatsHandler()
	codeNamesHandler := handlers.NewCodeNamesHandler()
	runEventsHandler := handlers.NewRunEventsHandler()
	practiceProblemsHandler := handlers.NewPracticeProblemsHandler()
	practicePickHandler := handlers.NewPracticePickHandler()
	practiceRunsHandler := handlers.NewPracticeRunsHandler()
	practiceRatingsHandler := handlers.NewPracticeRatingsHandler()
	practiceReviewsHandler := handlers.NewPracticeReviewsHandler()
	practiceGenerationsHandler := handlers.NewPracticeGenerationsHandler()
	practiceGenerationRejectsHandler := handlers.NewPracticeGenerationRejectsHandler()
	practiceFlagsHandler := handlers.NewPracticeFlagsHandler()
	practiceReviewAIHandler := handlers.NewPracticeReviewAIHandler()
	practiceReviewAILinesHandler := handlers.NewPracticeReviewAILinesHandler()
	practiceExplanationsHandler := handlers.NewPracticeExplanationsHandler()
	practiceHandler := handlers.NewPracticeHandler()
	practiceSkillsHandler := handlers.NewPracticeSkillsHandler()
	practiceGenerateHandler := handlers.NewPracticeGenerateHandler()
	onboardingHandler := handlers.NewOnboardingHandler()
	onboardingPlacementHandler := handlers.NewOnboardingPlacementHandler()
	adminStudentsHandler := handlers.NewAdminStudentsHandler()
	cliDownloadsHandler := handlers.NewCLIDownloadsHandler()

	route.Get("/cli/{file}", cliDownloadsHandler.Show).Name("cli.downloads.show")

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", authHandler.ShowLogin).Name("login")
		route.Post("/login", authHandler.Login)
		route.Get("/register", authHandler.ShowRegister).Name("register")
		route.Post("/register", authHandler.Register)
		route.Get("/forgot-password", authHandler.ShowForgotPassword).Name("password.request")
		route.Post("/forgot-password", authHandler.SendResetLink).Name("password.email")
		route.Get("/reset-password/{token}", authHandler.ShowResetPassword).Name("password.reset")
		route.Post("/reset-password", authHandler.ResetPassword).Name("password.update")
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", authHandler.Logout).Name("logout")
		route.Get("/password/new", authHandler.ShowNewPassword).Name("password.new")
		route.Put("/password/new", authHandler.StoreNewPassword).Name("password.new.store")
	})

	// A student with a temporary password reaches only the routes above.
	route.Middleware(auth.Authenticate{}, access.PasswordChanged{}).Group(func(route *routing.Router) {
		route.Get("/", func(*web.Request) *web.Response {
			return web.RedirectRoute("dashboard")
		})
		route.Get("/change-password", authHandler.ShowChangePassword).Name("password.change")
		route.Put("/change-password", authHandler.ChangePassword)
		route.Get("/dashboard", dashboardHandler.Show).Name("dashboard")
		route.Get("/onboarding", onboardingHandler.Show).Name("onboarding.show")
		route.Post("/onboarding", onboardingHandler.Store).Name("onboarding.store")
		route.Delete("/onboarding", onboardingHandler.Destroy).Name("onboarding.destroy")
		route.Get("/onboarding/placement", onboardingPlacementHandler.Show).Name("onboarding.placement.show")
		route.Post("/onboarding/placement", onboardingPlacementHandler.Store).Name("onboarding.placement.store")
		// The tutor client reads events, so errors come back as JSON, not as a redirect.
		route.JSON().Post("/tutor/answers", tutorAnswerHandler.Store).Name("tutor.answers.store")
		route.JSON().Post("/runs", runsHandler.Store).Name("runs.store")
		route.JSON().Post("/formats", formatsHandler.Store).Name("formats.store")
		route.JSON().Post("/code-names", codeNamesHandler.Store).Name("code-names.store")
		route.JSON().Get("/runs/{run}", runsHandler.Show).Name("runs.show")
		route.Get("/runs/{run}/events", runEventsHandler.Index).Name("runs.events.index")
		route.JSON().Post("/runs/{run}/stop", runStopsHandler.Store).Name("runs.stop.store")
		route.JSON().Get("/practice/pick", practicePickHandler.Show).Name("practice.pick.show")
		route.JSON().Get("/practice/ratings", practiceRatingsHandler.Index).Name("practice.ratings.index")
		route.JSON().Get("/practice/reviews", practiceReviewsHandler.Index).Name("practice.reviews.index")
		route.Get("/practice", practiceHandler.Index).Name("practice.index")
		route.Get("/practice/skills", practiceSkillsHandler.Index).Name("practice.skills.index")
		route.Get("/practice/generate", practiceGenerateHandler.Show).Name("practice.generate.show")
		route.Get("/practice/problems/{problem}", practiceProblemsHandler.Show).Name("practice.problems.show")
		route.JSON().Post("/practice/problems/{problem}/runs", practiceRunsHandler.Store).Name("practice.problems.runs.store")
		route.JSON().Post("/practice/problems/{problem}/flags", practiceFlagsHandler.Store).Name("practice.problems.flags.store")
		route.Get("/practice/problems/{problem}/review-ai", practiceReviewAIHandler.Show).Name("practice.problems.review-ai.show")
		route.JSON().Post("/practice/problems/{problem}/review-ai/lines", practiceReviewAILinesHandler.Store).Name("practice.problems.review-ai.lines.store")
		route.JSON().Post("/practice/problems/{problem}/explanations", practiceExplanationsHandler.Store).Name("practice.problems.explanations.store")
		route.JSON().Get("/practice/generations", practiceGenerationsHandler.Index).Name("practice.generations.index")
		route.JSON().Post("/practice/generations", practiceGenerationsHandler.Store).Name("practice.generations.store")
		route.JSON().Get("/practice/generations/rejects", practiceGenerationRejectsHandler.Index).Name("practice.generations.rejects.index")
		route.JSON().Get("/practice/generations/{generation}", practiceGenerationsHandler.Show).Name("practice.generations.show")
		route.Get("/media/{path...}", mediaHandler.Show).Name("media.show")
		route.JSON().Get("/search", searchHandler.Index).Name("search.index")
		route.Get("/settings", settingsHandler.Show).Name("settings.show")
		route.Post("/settings/cli-tokens", cliTokensHandler.Store).Name("settings.cli-tokens.store")
		route.Delete("/settings/cli-tokens/{token}", cliTokensHandler.Destroy).Name("settings.cli-tokens.destroy")
		route.Get("/paths", pathsHandler.Index).Name("paths.index")
		route.Get("/paths/{path}", pathsHandler.Show).Name("paths.show")
		route.Put("/paths/{path}/follow", followedPathHandler.Update).Name("paths.follow.update")
		route.Get("/courses/{course}", coursesHandler.Show).Name("courses.show")
		route.Get("/courses/{course}/lessons/{lesson}", lessonsHandler.Show).Name("lessons.show")
		route.Post("/courses/{course}/lessons/{lesson}/completion", lessonCompletionHandler.Store).Name("lessons.completion.store")
		route.JSON().Post("/courses/{course}/lessons/{lesson}/solution", lessonSolutionHandler.Store).Name("lessons.solution.store")
		route.JSON().Post("/courses/{course}/lessons/{lesson}/quiz-answers", quizAnswersHandler.Store).Name("lessons.quiz-answers.store")
		route.JSON().Get("/courses/{course}/lessons/{lesson}/tutor-chat", tutorChatHandler.Show).Name("lessons.tutor-chat.show")
		route.JSON().Delete("/courses/{course}/lessons/{lesson}/tutor-chat", tutorChatHandler.Destroy).Name("lessons.tutor-chat.destroy")

		// The admin manages the students. A student gets 403 here.
		route.Middleware(access.Admin{}).Group(func(route *routing.Router) {
			route.Get("/admin/students", adminStudentsHandler.Index).Name("admin.students.index")
			route.Post("/admin/students", adminStudentsHandler.Store).Name("admin.students.store")
			route.Get("/admin/students/{student}", adminStudentsHandler.Show).Name("admin.students.show")
			route.Delete("/admin/students/{student}", adminStudentsHandler.Destroy).Name("admin.students.destroy")
			route.Put("/admin/students/{student}/password", adminStudentsHandler.ResetPassword).Name("admin.students.password.update")
			route.Post("/admin/students/{student}/disable", adminStudentsHandler.Disable).Name("admin.students.disable")
			route.Post("/admin/students/{student}/enable", adminStudentsHandler.Enable).Name("admin.students.enable")
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
