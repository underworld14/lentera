// Package cli is the lentera command. It runs the checks of a project lesson
// on the learner's machine and posts the result to the app.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"lentera/checkspec"
)

// defaultURL is the address of the app on the owner's machine.
const defaultURL = "http://localhost:8000"

// Version is the build of the command. scripts/bundle.sh sets it with
// -ldflags "-X lentera/cli.Version=...".
var Version = "dev"

// ErrFailed ends a check where a step failed. The command exits with 1
// and prints no error, because the steps already show the cause.
var ErrFailed = errors.New("the check failed")

// Command returns the lentera command.
func Command() *cobra.Command {
	return newCommand(ShellRunner{})
}

func newCommand(runner Runner) *cobra.Command {
	root := &cobra.Command{
		Use:           "lentera",
		Short:         "Check Lentera project lessons on this machine",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(loginCommand(), checkCommand(runner), statusCommand())
	return root
}

func loginCommand() *cobra.Command {
	var appURL string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Save the app URL and a CLI token from Settings",
		Long: "Save the app URL and a CLI token. Make the token in Settings of the app.\n" +
			"The command reads the token from stdin and does not show it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if appURL == "" {
				appURL = defaultURL
				if cfg, err := loadConfig(); err == nil {
					appURL = cfg.URL
				}
			}
			if f, ok := cmd.InOrStdin().(*os.File); ok {
				if info, err := f.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
					fmt.Fprint(cmd.ErrOrStderr(), "Paste the CLI token from Settings, then push Enter: ")
				}
			}
			token, err := readToken(cmd.InOrStdin())
			if err != nil {
				return err
			}
			cfg := Config{URL: strings.TrimRight(appURL, "/"), Token: token}
			u, err := newClient(cfg).user(cmd.Context())
			if err != nil {
				return err
			}
			path, err := saveConfig(cfg)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Signed in as %s at %s.\n", u.Name, cfg.URL)
			fmt.Fprintf(out, "The token is in %s.\n", path)
			return nil
		},
	}
	cmd.Flags().StringVar(&appURL, "url", "", "URL of the app (default: the saved URL or "+defaultURL+")")
	return cmd
}

func readToken(in io.Reader) (string, error) {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read the token: %w", err)
	}
	token := strings.TrimSpace(line)
	if token == "" {
		return "", errors.New("no token. Make a token in Settings and paste it")
	}
	return token, nil
}

func checkCommand(runner Runner) *cobra.Command {
	var baseURL, dir string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "check <course>/<lesson>",
		Short: "Run the checks of a project lesson in this folder",
		Long: "Run the checks of a project lesson in the project folder and send the result to the app.\n" +
			"Copy the command from the lesson page.",
		Example: "  lentera check go-servers/012-users-api --base-url http://localhost:8080",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			course, lesson, ok := strings.Cut(args[0], "/")
			if !ok || course == "" || lesson == "" || strings.Contains(lesson, "/") {
				return errors.New("use the form <course>/<lesson>. Copy the command from the lesson page")
			}
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			api := newClient(cfg)
			checks, err := api.checks(cmd.Context(), course, lesson)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s (%s/%s)\n", checks.Title, course, lesson)
			for _, need := range checks.Needs {
				fmt.Fprintf(out, "This lesson needs: %s\n", need)
			}
			for _, text := range checks.Unparsed {
				fmt.Fprintf(out, "Check this yourself, the CLI cannot read it: %s\n", text)
			}
			for _, step := range checks.ManualSteps() {
				fmt.Fprintf(out, "Check this yourself, the CLI cannot run it: %s\n", step.Label())
			}
			runnable := checks.RunnableSteps()
			if len(runnable) == 0 {
				return errors.New("this lesson has no checks that the CLI can run. Tick the items on the lesson page and mark the lesson as done")
			}
			if baseURL == "" && checks.BaseURL != nil {
				baseURL = *checks.BaseURL
			}
			if baseURL == "" && checks.NeedsBaseURL() {
				return errors.New("this lesson sends requests to a relative URL. Start the project, then run the check again with --base-url, for example --base-url http://localhost:8080")
			}
			steps := &stepRunner{
				runner: runner, http: newHTTPClient(timeout), dir: dir, baseURL: baseURL, timeout: timeout,
				vars: map[string]string{"baseURL": strings.TrimRight(baseURL, "/")},
			}
			result := checkspec.Result{Steps: make([]checkspec.StepResult, len(runnable))}
			for i, step := range runnable {
				result.Steps[i] = steps.run(cmd.Context(), step)
				printStep(out, result.Steps[i])
			}
			saved, err := api.postResult(cmd.Context(), course, lesson, result)
			if err != nil {
				return err
			}
			if !saved.Passed {
				failed := 0
				for _, s := range result.Steps {
					if !s.Passed {
						failed++
					}
				}
				fmt.Fprintf(out, "Failed: %d of %d steps failed. The result is on the lesson page.\n", failed, len(result.Steps))
				return ErrFailed
			}
			switch {
			case saved.Completed && saved.XP > 0:
				fmt.Fprintf(out, "Passed. The lesson is complete. +%d XP\n", saved.XP)
			case saved.Completed:
				fmt.Fprintln(out, "Passed. The lesson is complete.")
			default:
				fmt.Fprintln(out, "Passed. You completed this lesson before.")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&baseURL, "base-url", "", "base URL for checks with a relative URL, for example http://localhost:8080")
	cmd.Flags().StringVar(&dir, "dir", ".", "project folder")
	cmd.Flags().DurationVar(&timeout, "timeout", time.Minute, "time limit of each step")
	return cmd
}

func printStep(out io.Writer, step checkspec.StepResult) {
	if step.Passed {
		fmt.Fprintf(out, "  PASS  %s\n", step.Title)
		return
	}
	fmt.Fprintf(out, "  FAIL  %s\n", step.Title)
	for _, line := range strings.Split(step.Output, "\n") {
		fmt.Fprintf(out, "        %s\n", line)
	}
}

func statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the app URL and the signed-in user",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			path, err := ConfigPath()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "App:    %s\n", cfg.URL)
			fmt.Fprintf(out, "Config: %s\n", path)
			u, err := newClient(cfg).user(cmd.Context())
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "User:   %s\n", u.Name)
			return nil
		},
	}
}
