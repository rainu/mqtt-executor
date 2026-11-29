package config

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNumberConfiguration(t *testing.T) {
	dir, err := ioutil.TempDir("", "mqtt-number-config-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "config.json")
	data := `{"number":[{"name":"Volume","topic":"cmnd/__DEVICE_ID__/volume","min":0,"max":100,"unit":"%","state_interval":"10s","command":{"name":"set-volume"},"state_command":{"name":"get-volume"}}]}`
	if err := ioutil.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	conf, err := LoadTopicConfiguration(file, "device1")
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Number) != 1 || conf.Number[0].Topic != "cmnd/device1/volume" ||
		conf.Number[0].Step != 1 || time.Duration(conf.Number[0].StateInterval) != 10*time.Second {
		t.Fatalf("unexpected number config: %+v", conf.Number)
	}
}

func TestNumberConfigurationInvalid(t *testing.T) {
	base := Number{
		Name: "Volume", Topic: "cmnd/device/volume", Min: 0, Max: 100, Step: 1,
		Command: Command{Name: "set"}, StateCommand: Command{Name: "read"},
	}
	tests := []struct {
		name string
		edit func(*Number)
		want string
	}{
		{"name", func(n *Number) { n.Name = "" }, "name"},
		{"topic", func(n *Number) { n.Topic = "bad/+" }, "topic"},
		{"range", func(n *Number) { n.Max = 0 }, "max"},
		{"step", func(n *Number) { n.Step = -1 }, "step"},
		{"interval", func(n *Number) { n.StateInterval = Interval(-time.Second) }, "state_interval"},
		{"switch range", func(n *Number) { n.AsSwitch = true }, "as_switch"},
		{"write command", func(n *Number) { n.Command.Name = "" }, "command"},
		{"read command", func(n *Number) { n.StateCommand.Name = "" }, "state_command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := base
			tt.edit(&n)
			if err := validateNumber(n); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("validateNumber(%+v) = %v, want %q", n, err, tt.want)
			}
		})
	}
}

func TestNumberAndTriggerCannotShareTopic(t *testing.T) {
	conf := TopicConfigurations{
		Trigger: []Trigger{{Name: "A", Topic: "cmnd/shared", Command: Command{Name: "true"}}},
		Number: []Number{{
			Name: "B", Topic: "cmnd/shared", Min: 0, Max: 100, Step: 1,
			Command: Command{Name: "true"}, StateCommand: Command{Name: "true"},
		}},
	}
	if err := conf.validate(); err == nil || !strings.Contains(err.Error(), "command topic already used") {
		t.Fatalf("validate = %v", err)
	}
}

func TestNumberAsSwitchValid(t *testing.T) {
	n := Number{
		Name: "Mute", Topic: "cmnd/device/mute", Min: 0, Max: 1, Step: 1, AsSwitch: true,
		Command: Command{Name: "set"}, StateCommand: Command{Name: "read"},
	}
	if err := validateNumber(n); err != nil {
		t.Fatal(err)
	}
}
