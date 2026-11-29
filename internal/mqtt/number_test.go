package mqtt

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	MQTT "github.com/eclipse/paho.mqtt.golang"
	"github.com/rainu/mqtt-executor/internal/cmd"
	"github.com/rainu/mqtt-executor/internal/mqtt/config"
)

type numberTestClient struct {
	MQTT.Client
	mu       sync.Mutex
	messages map[string][]string
	handlers map[string]MQTT.MessageHandler
}

func (f *numberTestClient) Publish(topic string, _ byte, _ bool, payload interface{}) MQTT.Token {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.messages == nil {
		f.messages = map[string][]string{}
	}
	f.messages[topic] = append(f.messages[topic], fmt.Sprint(payload))
	return nil
}

func (f *numberTestClient) Subscribe(topic string, _ byte, callback MQTT.MessageHandler) MQTT.Token {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.handlers == nil {
		f.handlers = map[string]MQTT.MessageHandler{}
	}
	f.handlers[topic] = callback
	return nil
}

func (f *numberTestClient) Unsubscribe(_ ...string) MQTT.Token { return nil }

func (f *numberTestClient) last(topic string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	messages := f.messages[topic]
	if len(messages) == 0 {
		return ""
	}
	return messages[len(messages)-1]
}

func TestParseCommandValue(t *testing.T) {
	number := config.Number{Min: 0, Max: 100, Step: 5}
	for _, input := range []string{"0", "35", "100", " 5 "} {
		if _, err := parseCommandValue(input, number); err != nil {
			t.Errorf("%q: %v", input, err)
		}
	}
	for _, input := range []string{"", "NaN", "Inf", "101", "-1", "35.5", "35;touch /tmp/nope"} {
		if _, err := parseCommandValue(input, number); err == nil {
			t.Errorf("%q unexpectedly accepted", input)
		}
	}
}

func TestNumberCommandAndObservedState(t *testing.T) {
	dir, err := ioutil.TempDir("", "mqtt-number-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	stateFile := filepath.Join(dir, "state")
	if err := ioutil.WriteFile(stateFile, []byte("10"), 0600); err != nil {
		t.Fatal(err)
	}
	number := config.Number{
		Name: "Volume", Topic: "cmnd/host/volume", Min: 0, Max: 100, Step: 5,
		Command: config.Command{
			Name:      "/bin/sh",
			Arguments: []string{"-c", `printf '%s' "$2" > "$1"`, "sh", stateFile},
		},
		StateCommand: config.Command{Name: "/bin/cat", Arguments: []string{stateFile}},
	}
	client := &numberTestClient{}
	worker := &NumberWorker{
		Executor: cmd.NewCommandExecutor(), MqttClient: client,
		ctx: context.Background(), locks: map[string]*sync.Mutex{number.Topic: {}},
	}

	worker.apply(number, "35")
	if data, _ := ioutil.ReadFile(stateFile); string(data) != "35" {
		t.Fatalf("command did not receive value as an argument: %q", data)
	}
	if got := client.last(number.Topic + "/VALUE"); got != "35" {
		t.Fatalf("state = %q", got)
	}

	worker.apply(number, "35;touch /tmp/nope")
	if got := client.last(number.Topic + "/ERROR"); !strings.Contains(got, "invalid value") {
		t.Fatalf("error = %q", got)
	}
	if data, _ := ioutil.ReadFile(stateFile); string(data) != "35" {
		t.Fatalf("invalid command changed state: %q", data)
	}

	number.Command.Name = "/bin/false"
	worker.apply(number, "40")
	if got := client.last(number.Topic + "/ERROR"); got != "command failed" {
		t.Fatalf("error = %q", got)
	}
	if got := client.last(number.Topic + "/VALUE"); got != "35" {
		t.Fatalf("failed write reported requested value: %q", got)
	}

	number.StateCommand.Name = "/bin/false"
	worker.publishState(number)
	if got := client.last(number.Topic + "/VALUE"); got != NumberStateUnknown {
		t.Fatalf("failed read state = %q", got)
	}
}

func TestNumberInitialReadAndClose(t *testing.T) {
	number := config.Number{
		Name: "Volume", Topic: "cmnd/host/volume", Min: 0, Max: 100, Step: 1,
		Command:      config.Command{Name: "/bin/true"},
		StateCommand: config.Command{Name: "/bin/echo", Arguments: []string{"42"}},
	}
	client := &numberTestClient{}
	worker := &NumberWorker{Executor: cmd.NewCommandExecutor(), MqttClient: client}
	worker.Initialise(1, 1, []config.Number{number})
	deadline := time.Now().Add(2 * time.Second)
	for client.last(number.Topic+"/VALUE") != "42" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := client.last(number.Topic + "/VALUE"); got != "42" {
		t.Fatalf("initial state = %q", got)
	}
	if err := worker.Close(time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestNumberMultipleInitialAndReconnectStates(t *testing.T) {
	// The module targets pre-Go-1.22 range semantics. Keep the loop running
	// before its goroutines so a captured range variable is exposed reliably.
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	numbers := []config.Number{
		{Name: "First", Topic: "test/first", Min: 0, Max: 100, Step: 1,
			Command:      config.Command{Name: "/bin/true"},
			StateCommand: config.Command{Name: "/bin/echo", Arguments: []string{"21"}}},
		{Name: "Second", Topic: "test/second", Min: 0, Max: 100, Step: 1,
			Command:      config.Command{Name: "/bin/true"},
			StateCommand: config.Command{Name: "/bin/echo", Arguments: []string{"42"}}},
	}
	client := &numberTestClient{}
	worker := &NumberWorker{Executor: cmd.NewCommandExecutor(), MqttClient: client}
	worker.Initialise(1, 1, numbers)
	defer func() {
		if err := worker.Close(time.Second); err != nil {
			t.Error(err)
		}
	}()
	check := func(phase string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if client.last("test/first/VALUE") == "21" && client.last("test/second/VALUE") == "42" {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("%s: first=%q second=%q", phase, client.last("test/first/VALUE"), client.last("test/second/VALUE"))
	}
	check("initial")
	client.mu.Lock()
	client.messages = nil
	client.mu.Unlock()
	worker.ReInitialise()
	check("reconnect")
}
