package main

import (
	"context"
	"fmt"
	"io"

	"github.com/anhtn1980/opennetmanager/internal/version"
)

func init() {
	Register(Command{
		Name:    "version",
		Summary: "print build information",
		Run: func(_ context.Context, _ []string, stdout, _ io.Writer) int {
			fmt.Fprintln(stdout, version.Get())
			return 0
		},
	})
}
