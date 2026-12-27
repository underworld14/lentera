package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&ContentCheck{},
	&ContentVerify{},
	&SandboxRestart{},
	&PracticeImport{},
	&PracticeBakeOff{},
	&PracticeStock{},
	&DBSnapshot{},
	&SandboxLoad{},
}
