package services

import (
	"context"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/content"
	"app/render"
	"app/runner"
	"app/tutor"
)

type Services struct {
	Content *content.Store
	// MediaDir is the folder of the course media. Content media paths,
	// such as offline/videos/a.mp4, are relative to it.
	MediaDir string
	// VideoMap is the path of video-map.json. It maps a video file name to
	// a Drive file id. The file is not committed.
	VideoMap string
	// Markdown renders lesson text. Media links point to the media route.
	Markdown    *render.Renderer
	Tutor       tutor.Tutor
	TutorLimits TutorLimits
	// Generator is the LLM client of the practice problem generator. It
	// uses GENERATOR_MODEL, or LLM_MODEL when that is empty.
	Generator tutor.Tutor
	// GeneratorLLM is the configuration of Generator. The bake-off and the
	// stock commands build clients for other models from it.
	GeneratorLLM tutor.Config
	// BakeOffModels maps the bake-off model names to provider model ids,
	// as "name=provider/id,...". It comes from BAKEOFF_MODEL_MAP.
	BakeOffModels string
	// BakeOffPrices gives the price in US dollars of one million prompt
	// and completion tokens of a bake-off model, as "name=0.1/0.4,...". It
	// comes from BAKEOFF_PRICES. The bake-off uses it only when the
	// provider sends no cost.
	BakeOffPrices string
	// GenerationsPerHour limits the generation requests of a user.
	GenerationsPerHour int
	// MaterialsDir is the folder of the private materials, such as the
	// problem-specifications clone for the practice bank.
	MaterialsDir string
	// CLIDir holds the lentera CLI builds that /cli/ serves, as
	// lentera-<os>-<arch>. It comes from CLI_DIR. Empty: no downloads.
	CLIDir string
	// PracticeConcepts is the path of the file that maps each practice
	// concept to the lessons that unlock it. A missing file unlocks all.
	PracticeConcepts string
	// Sandbox runs learner code. It is the always-on Docker container.
	Sandbox runner.Sandbox
}

// TutorLimits keep the tutor cost low. They come from the server env.
type TutorLimits struct {
	PerMinute     int
	PerDay        int
	MonthlyTokens int64
}

func New(env *config.Env, app *laravel.App) Services {
	base := app.Config().App.BasePath
	mediaDir := appPath(base, env.String("MEDIA_DIR", ""))
	videoMap := appPath(base, env.String("VIDEO_MAP", ""))
	if videoMap == "" && mediaDir != "" {
		videoMap = filepath.Join(mediaDir, "video-map.json")
	}
	materialsDir := appPath(base, env.String("MATERIALS_DIR", "materials"))
	practiceConcepts := appPath(base, env.String("PRACTICE_CONCEPTS", ""))
	if practiceConcepts == "" {
		practiceConcepts = filepath.Join(materialsDir, "practice-concepts.json")
	}
	llm := tutor.Config{
		BaseURL: env.String("LLM_BASE_URL", "https://openrouter.ai/api/v1"),
		APIKey:  env.String("LLM_API_KEY", ""),
		Model:   env.String("LLM_MODEL", ""),

		ReasoningEffort: env.String("LLM_REASONING_EFFORT", ""),
		FallbackModels:  strings.FieldsFunc(env.String("LLM_FALLBACK_MODELS", ""), func(r rune) bool { return r == ',' || r == ' ' }),
	}
	generator := llm
	generator.Model = env.String("GENERATOR_MODEL", llm.Model)
	return Services{
		Content:            content.New(appPath(base, env.String("CONTENT_DIR", ""))),
		MediaDir:           mediaDir,
		VideoMap:           videoMap,
		Markdown:           render.New("/media/"),
		MaterialsDir:       materialsDir,
		CLIDir:             appPath(base, env.String("CLI_DIR", "")),
		PracticeConcepts:   practiceConcepts,
		Tutor:              tutor.NewClient(llm),
		Generator:          tutor.NewClient(generator),
		GeneratorLLM:       generator,
		BakeOffModels:      env.String("BAKEOFF_MODEL_MAP", ""),
		BakeOffPrices:      env.String("BAKEOFF_PRICES", ""),
		GenerationsPerHour: env.Int("GENERATIONS_PER_HOUR", 20),
		TutorLimits: TutorLimits{
			PerMinute:     env.Int("LLM_REQUESTS_PER_MINUTE", 6),
			PerDay:        env.Int("LLM_REQUESTS_PER_DAY", 200),
			MonthlyTokens: int64(env.Int("LLM_MONTHLY_TOKEN_CAP", 2_000_000)),
		},
		Sandbox: sandbox(env),
	}
}

// sandbox is the offline sandbox and the network sandbox (LEN-071). The
// network sandbox, its proxy and its internal network take their names from
// SANDBOX_CONTAINER.
func sandbox(env *config.Env) *runner.Pair {
	image := env.String("RUNNER_IMAGE", "lentera-runner:latest")
	name := env.String("SANDBOX_CONTAINER", "lentera-sandbox")
	memory := env.String("SANDBOX_MEMORY", "512m")
	pids := env.Int("SANDBOX_PIDS", 256)
	return &runner.Pair{
		Offline: &runner.Docker{Image: image, Container: name, Memory: memory, PIDs: pids},
		Online: &runner.Docker{Image: image, Container: name + "-net", Memory: memory, PIDs: pids,
			Proxy: &runner.Proxy{
				Image:     image,
				Container: name + "-proxy",
				Network:   name + "-internal",
				Allow:     strings.Split(env.String("SANDBOX_ALLOW", runner.DefaultAllow), ","),
			},
		},
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// appPath resolves a relative folder from .env against the application
// root, so the binary finds it from any working directory.
func appPath(base, dir string) string {
	if dir == "" || filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(base, dir)
}
