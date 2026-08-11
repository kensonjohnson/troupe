// Package config decodes troupe's JSON configuration files.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/kensonjohnson/troupe/internal/command"
	"github.com/kensonjohnson/troupe/internal/output"
)

// Config is the configuration loaded from a JSON document.
type Config struct {
	Commands []command.Command
	Options  Options
}

// Options contains only the options explicitly set in a configuration file.
type Options struct {
	Prefix      *string
	Color       *string
	Raw         *bool
	KillOnFail  *bool
	KillTimeout *time.Duration
	Restart     *int
}

type document struct {
	Commands json.RawMessage `json:"commands"`
	Options  json.RawMessage `json:"options"`
}

type rawCommand struct {
	Command json.RawMessage `json:"command"`
	Name    json.RawMessage `json:"name"`
	Color   json.RawMessage `json:"color"`
}

type rawOptions struct {
	Prefix      json.RawMessage `json:"prefix"`
	Color       json.RawMessage `json:"color"`
	Raw         json.RawMessage `json:"raw"`
	KillOnFail  json.RawMessage `json:"killOnFail"`
	KillTimeout json.RawMessage `json:"killTimeout"`
	Restart     json.RawMessage `json:"restart"`
}

// Load reads, decodes, and validates a JSON configuration file.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read configuration %q: %w", path, err)
	}
	return Decode(data)
}

// Decode strictly decodes and validates a JSON configuration document.
func Decode(data []byte) (Config, error) {
	var document document
	if err := decodeStrict(data, &document); err != nil {
		return Config{}, fmt.Errorf("invalid JSON configuration: %w", err)
	}
	if document.Commands == nil {
		return Config{}, fmt.Errorf("invalid configuration: commands is required")
	}
	if isNull(document.Commands) {
		return Config{}, fmt.Errorf("invalid configuration: commands must be an array")
	}

	var rawCommands []json.RawMessage
	if err := json.Unmarshal(document.Commands, &rawCommands); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: commands must be an array: %w", err)
	}
	if len(rawCommands) == 0 {
		return Config{}, fmt.Errorf("invalid configuration: commands must not be empty")
	}

	commands := make([]command.Command, len(rawCommands))
	names := make(map[string]struct{}, len(rawCommands))
	for index, raw := range rawCommands {
		var item rawCommand
		if err := decodeStrict(raw, &item); err != nil {
			return Config{}, fmt.Errorf("invalid configuration: commands[%d]: %w", index, err)
		}
		text, err := requiredString(item.Command, fmt.Sprintf("commands[%d].command", index))
		if err != nil {
			return Config{}, err
		}
		if strings.TrimSpace(text) == "" {
			return Config{}, fmt.Errorf("invalid configuration: commands[%d].command must not be empty", index)
		}
		commands[index].Text = text

		if item.Name != nil {
			name, err := optionalString(item.Name, fmt.Sprintf("commands[%d].name", index))
			if err != nil {
				return Config{}, err
			}
			if strings.TrimSpace(name) == "" {
				return Config{}, fmt.Errorf("invalid configuration: commands[%d].name must not be empty", index)
			}
			if _, duplicate := names[name]; duplicate {
				return Config{}, fmt.Errorf("invalid configuration: duplicate command name %q", name)
			}
			names[name] = struct{}{}
			commands[index].Name = name
		}

		if item.Color != nil {
			color, err := optionalString(item.Color, fmt.Sprintf("commands[%d].color", index))
			if err != nil {
				return Config{}, err
			}
			if !output.ValidLabelColor(color) {
				return Config{}, fmt.Errorf("invalid configuration: commands[%d].color %q (want black, red, green, yellow, blue, magenta, cyan, or white)", index, color)
			}
			commands[index].Color = color
		}
	}

	options, err := decodeOptions(document.Options)
	if err != nil {
		return Config{}, err
	}
	return Config{Commands: commands, Options: options}, nil
}

func decodeOptions(raw json.RawMessage) (Options, error) {
	if raw == nil {
		return Options{}, nil
	}
	if isNull(raw) {
		return Options{}, fmt.Errorf("invalid configuration: options must be an object")
	}

	var value rawOptions
	if err := decodeStrict(raw, &value); err != nil {
		return Options{}, fmt.Errorf("invalid configuration: options: %w", err)
	}
	var options Options
	if value.Prefix != nil {
		prefix, err := optionalString(value.Prefix, "options.prefix")
		if err != nil {
			return Options{}, err
		}
		if prefix != "index" && prefix != "name" && prefix != "none" {
			return Options{}, fmt.Errorf("invalid configuration: options.prefix %q (want index, name, or none)", prefix)
		}
		options.Prefix = &prefix
	}
	if value.Color != nil {
		color, err := optionalString(value.Color, "options.color")
		if err != nil {
			return Options{}, err
		}
		if color != "auto" && color != "always" && color != "never" {
			return Options{}, fmt.Errorf("invalid configuration: options.color %q (want auto, always, or never)", color)
		}
		options.Color = &color
	}
	if value.Raw != nil {
		raw, err := optionalBool(value.Raw, "options.raw")
		if err != nil {
			return Options{}, err
		}
		options.Raw = &raw
	}
	if value.KillOnFail != nil {
		killOnFail, err := optionalBool(value.KillOnFail, "options.killOnFail")
		if err != nil {
			return Options{}, err
		}
		options.KillOnFail = &killOnFail
	}
	if value.KillTimeout != nil {
		value, err := optionalString(value.KillTimeout, "options.killTimeout")
		if err != nil {
			return Options{}, err
		}
		duration, err := time.ParseDuration(value)
		if err != nil {
			return Options{}, fmt.Errorf("invalid configuration: options.killTimeout %q: %w", value, err)
		}
		if duration < 0 {
			return Options{}, fmt.Errorf("invalid configuration: options.killTimeout must not be negative")
		}
		options.KillTimeout = &duration
	}
	if value.Restart != nil {
		restart, err := optionalInt(value.Restart, "options.restart")
		if err != nil {
			return Options{}, err
		}
		if restart < 0 {
			return Options{}, fmt.Errorf("invalid configuration: options.restart must not be negative")
		}
		options.Restart = &restart
	}
	return options, nil
}

func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}

func requiredString(raw json.RawMessage, path string) (string, error) {
	if raw == nil {
		return "", fmt.Errorf("invalid configuration: %s is required", path)
	}
	return optionalString(raw, path)
}

func optionalString(raw json.RawMessage, path string) (string, error) {
	if isNull(raw) {
		return "", fmt.Errorf("invalid configuration: %s must be a string", path)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("invalid configuration: %s must be a string", path)
	}
	return value, nil
}

func optionalBool(raw json.RawMessage, path string) (bool, error) {
	if isNull(raw) {
		return false, fmt.Errorf("invalid configuration: %s must be a boolean", path)
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, fmt.Errorf("invalid configuration: %s must be a boolean", path)
	}
	return value, nil
}

func optionalInt(raw json.RawMessage, path string) (int, error) {
	if isNull(raw) {
		return 0, fmt.Errorf("invalid configuration: %s must be an integer", path)
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("invalid configuration: %s must be an integer", path)
	}
	return value, nil
}

func isNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}
