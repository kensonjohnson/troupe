package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestDecodeValidConfiguration(t *testing.T) {
	data, err := os.ReadFile("testdata/valid.json")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := loaded.Commands[0].Name, "api"; got != want {
		t.Errorf("first name = %q, want %q", got, want)
	}
	if got, want := loaded.Commands[1].Color, "cyan"; got != want {
		t.Errorf("second color = %q, want %q", got, want)
	}
	if loaded.Options.Prefix == nil || *loaded.Options.Prefix != "name" {
		t.Errorf("prefix = %v, want name", loaded.Options.Prefix)
	}
	if loaded.Options.KillTimeout == nil || *loaded.Options.KillTimeout != 250*time.Millisecond {
		t.Errorf("kill timeout = %v, want 250ms", loaded.Options.KillTimeout)
	}
	if loaded.Options.Restart == nil || *loaded.Options.Restart != 2 {
		t.Errorf("restart = %v, want 2", loaded.Options.Restart)
	}
}

func TestDecodeLeavesOmittedOptionsUnset(t *testing.T) {
	loaded, err := Decode([]byte(`{"commands":[{"command":"printf ok"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Options != (Options{}) {
		t.Errorf("options = %#v, want no configured values", loaded.Options)
	}
}

func TestDecodeRejectsInvalidSchemaBeforeExecution(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{name: "unknown top-level field", json: `{"commands":[{"command":"true"}],"extra":true}`, want: "unknown field"},
		{name: "unknown command field", json: `{"commands":[{"command":"true","extra":true}]}`, want: "unknown field"},
		{name: "unknown option field", json: `{"commands":[{"command":"true"}],"options":{"extra":true}}`, want: "unknown field"},
		{name: "empty commands", json: `{"commands":[]}`, want: "commands must not be empty"},
		{name: "missing command", json: `{"commands":[{}]}`, want: "commands[0].command is required"},
		{name: "empty command", json: `{"commands":[{"command":""}]}`, want: "command must not be empty"},
		{name: "duplicate name", json: `{"commands":[{"command":"true","name":"api"},{"command":"true","name":"api"}]}`, want: "duplicate command name"},
		{name: "command color", json: `{"commands":[{"command":"true","color":"orange"}]}`, want: "commands[0].color"},
		{name: "prefix enum", json: `{"commands":[{"command":"true"}],"options":{"prefix":"bad"}}`, want: "options.prefix"},
		{name: "color enum", json: `{"commands":[{"command":"true"}],"options":{"color":"bad"}}`, want: "options.color"},
		{name: "duration", json: `{"commands":[{"command":"true"}],"options":{"killTimeout":"later"}}`, want: "options.killTimeout"},
		{name: "negative restart", json: `{"commands":[{"command":"true"}],"options":{"restart":-1}}`, want: "options.restart must not be negative"},
		{name: "wrong boolean type", json: `{"commands":[{"command":"true"}],"options":{"raw":"false"}}`, want: "options.raw must be a boolean"},
		{name: "null value", json: `{"commands":[{"command":"true"}],"options":{"raw":null}}`, want: "options.raw must be a boolean"},
		{name: "trailing document", json: `{"commands":[{"command":"true"}]} {}`, want: "invalid JSON configuration"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Decode([]byte(test.json))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Decode() error = %v, want substring %q", err, test.want)
			}
		})
	}
}
