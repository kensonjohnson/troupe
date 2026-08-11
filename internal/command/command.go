// Package command defines the command model shared by the CLI and runner.
package command

// Command is one shell command to execute. Name and Color are optional.
type Command struct {
	Name  string
	Text  string
	Color string
}
