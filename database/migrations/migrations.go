package migrations

import (
	"go.laravel.com/ai"
	"go.laravel.com/db"
)

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_03_123220_create_user_access_levels_table", Run: createUserAccessLevelsTable},
	{Name: "2026_12_03_123225_add_user_access_level_id_to_users_table", Run: addUserAccessLevelIdToUsersTable},
	{Name: "2026_12_03_125228_create_sidebar_menus_table", Run: createSidebarMenusTable},
	{Name: "2026_12_03_125237_create_sidebar_menu_user_access_level_table", Run: createSidebarMenuUserAccessLevelTable},
	{Name: "2026_12_13_000001_create_lesson_progress_table", Run: createLessonProgressTable},
	{Name: "2026_12_13_000002_create_tutor_usage_table", Run: createTutorUsageTable},
	{Name: "2026_12_13_000003_create_cli_tokens_table", Run: createCLITokensTable},
	{Name: "2026_12_13_000004_create_cli_check_results_table", Run: createCLICheckResultsTable},
	{Name: "2026_12_13_000005_create_xp_events_table", Run: createXPEventsTable},
	{Name: "2026_12_13_000006_add_daily_goal_xp_to_users_table", Run: addDailyGoalXPToUsersTable},
	{Name: "2026_12_13_000007_create_runs_table", Run: createRunsTable},
	{Name: "2026_12_13_000010_create_practice_problems_table", Run: createPracticeProblemsTable},
	{Name: "2026_12_13_000011_create_practice_ratings_table", Run: createPracticeRatingsTable},
	{Name: "2026_12_13_000012_create_practice_attempts_table", Run: createPracticeAttemptsTable},
	{Name: "2026_12_13_000013_add_practice_problem_to_runs_table", Run: addPracticeProblemToRunsTable},
	{Name: "2026_12_13_000014_create_practice_reviews_table", Run: createPracticeReviewsTable},
	{Name: "2026_12_13_000020_create_practice_generations_table", Run: createPracticeGenerationsTable},
	{Name: "2026_12_13_000021_add_generator_fields_to_practice_problems_table", Run: addGeneratorFieldsToPracticeProblemsTable},
	{Name: "2026_12_13_000022_create_practice_explanations_table", Run: createPracticeExplanationsTable},
	{Name: "2026_12_13_000030_add_onboarded_at_to_users_table", Run: addOnboardedAtToUsersTable},
	{Name: "2026_12_13_000040_drop_access_levels_and_sidebar_menus", Run: dropAccessLevelsAndSidebarMenus},
	{Name: "2026_12_13_000041_create_formats_table", Run: createFormatsTable},
	{Name: "2026_12_14_000001_add_roles_to_users_table", Run: addRolesToUsersTable},
	{Name: "2026_12_14_000002_create_practice_flags_table", Run: createPracticeFlagsTable},
	{Name: "2026_12_14_000003_create_solution_views_table", Run: createSolutionViewsTable},
	{Name: "2026_12_27_000000_add_path_id_to_users_table", Run: addPathIDToUsersTable},
	{Name: "2026_12_27_000001_create_ai_tables", Run: ai.CreateTables},
	{Name: "2026_12_27_000002_create_tutor_chats_table", Run: createTutorChatsTable},
}
