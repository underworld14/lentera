// Package lesson is the module of the Laravel for Go and Eino lessons. Its
// go.mod and go.sum are copied into each run, and this file makes the image
// download and compile the packages that the lessons import, so a run needs
// no network and compiles only the learner code.
package lesson

import (
	_ "github.com/cloudwego/eino/adk"
	_ "github.com/cloudwego/eino/components/document"
	_ "github.com/cloudwego/eino/components/embedding"
	_ "github.com/cloudwego/eino/components/indexer"
	_ "github.com/cloudwego/eino/components/model"
	_ "github.com/cloudwego/eino/components/prompt"
	_ "github.com/cloudwego/eino/components/retriever"
	_ "github.com/cloudwego/eino/components/tool"
	_ "github.com/cloudwego/eino/components/tool/utils"
	_ "github.com/cloudwego/eino/compose"
	_ "github.com/cloudwego/eino/flow/agent/react"
	_ "github.com/cloudwego/eino/schema"
	_ "go.laravel.com"
	_ "go.laravel.com/ai"
	_ "go.laravel.com/aitest"
	_ "go.laravel.com/auth"
	_ "go.laravel.com/cache"
	_ "go.laravel.com/config"
	_ "go.laravel.com/db"
	_ "go.laravel.com/db/sqlite"
	_ "go.laravel.com/event"
	_ "go.laravel.com/eventtest"
	_ "go.laravel.com/factory"
	_ "go.laravel.com/hash"
	_ "go.laravel.com/laraveltest"
	_ "go.laravel.com/middleware"
	_ "go.laravel.com/model"
	_ "go.laravel.com/queue"
	_ "go.laravel.com/queuetest"
	_ "go.laravel.com/rate"
	_ "go.laravel.com/routing"
	_ "go.laravel.com/schema"
	_ "go.laravel.com/validation"
	_ "go.laravel.com/validation/rule"
	_ "go.laravel.com/web"
)
