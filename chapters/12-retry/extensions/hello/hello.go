// Package hello is the smallest extension: one tool and one command, both called hello.
package hello

import (
	"context"

	"afz/agent"
	"afz/harness"
)

type helloArgs struct {
	Name string `json:"name"`
}

// Extension adds a tool and a command, both called hello.
func Extension(api *harness.ExtensionAPI) {
	api.RegisterTool(agent.NewTool("hello", "Say hello to someone by name.",
		[]byte(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`),
		func(ctx context.Context, args helloArgs) (string, error) { return greeting(args.Name), nil }))
	api.RegisterCommand(harness.Command{
		Name:        "hello",
		Description: "Say hello to someone by name: /hello <name>",
		Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
			ec.UI.Notify(greeting(args))
			return nil
		},
	})
}

func greeting(name string) string { return "Hello, " + name + "!" }
