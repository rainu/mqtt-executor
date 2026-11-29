package mqtt

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	MQTT "github.com/eclipse/paho.mqtt.golang"
	"github.com/rainu/mqtt-executor/internal/cmd"
	"github.com/rainu/mqtt-executor/internal/mqtt/config"
	"go.uber.org/zap"
)

const NumberStateSuffix = "VALUE"
const NumberErrorSuffix = "ERROR"
const NumberStateUnknown = "UNKNOWN"

// NumberWorker executes value-taking commands and reports observed state.
// Commands for one number are serialized so a read cannot overtake a write.
type NumberWorker struct {
	Executor   *cmd.CommandExecutor
	MqttClient MQTT.Client

	mu           sync.Mutex
	tasks        sync.WaitGroup
	cancel       context.CancelFunc
	ctx          context.Context
	closed       bool
	configs      []config.Number
	locks        map[string]*sync.Mutex
	subscribeQOS byte
	publishQOS   byte
}

func (n *NumberWorker) Initialise(subscribeQOS, publishQOS byte, numbers []config.Number) {
	n.ctx, n.cancel = context.WithCancel(context.Background())
	n.subscribeQOS, n.publishQOS = subscribeQOS, publishQOS
	n.configs = numbers
	n.locks = make(map[string]*sync.Mutex, len(numbers))
	// Populate the map before any callback or worker can read it.
	for _, number := range numbers {
		n.locks[number.Topic] = &sync.Mutex{}
	}
	for _, number := range numbers {
		number := number // Bind each asynchronous task to its own config (Go < 1.22).
		n.subscribe(number)
		n.startTask(func() { n.runStateLoop(number) })
	}
}

func (n *NumberWorker) subscribe(number config.Number) {
	n.MqttClient.Subscribe(number.Topic, n.subscribeQOS, func(_ MQTT.Client, message MQTT.Message) {
		payload := string(message.Payload())
		n.startTask(func() { n.apply(number, payload) })
	})
}

func (n *NumberWorker) ReInitialise() {
	for _, number := range n.configs {
		number := number // Also preserve the config for reconnect state reads.
		n.subscribe(number)
		n.startTask(func() { n.publishState(number) })
	}
}

func (n *NumberWorker) startTask(task func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	n.tasks.Add(1)
	go func() {
		defer n.tasks.Done()
		task()
	}()
}

func (n *NumberWorker) runStateLoop(number config.Number) {
	n.publishState(number)
	if number.StateInterval == 0 {
		return
	}
	ticker := time.NewTicker(time.Duration(number.StateInterval))
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			n.publishState(number)
		case <-n.ctx.Done():
			return
		}
	}
}

func (n *NumberWorker) publishState(number config.Number) {
	lock := n.locks[number.Topic]
	lock.Lock()
	defer lock.Unlock()
	n.publishStateLocked(number)
}

func (n *NumberWorker) publishStateLocked(number config.Number) {
	if n.ctx.Err() != nil {
		return
	}
	output, err := n.Executor.ExecuteCommandWithContext(number.StateCommand.Name, number.StateCommand.Arguments, n.ctx)
	if err != nil {
		if n.ctx.Err() != nil {
			return
		}
		n.publishError(number, "state command failed")
		n.MqttClient.Publish(number.Topic+"/"+NumberStateSuffix, n.publishQOS, false, NumberStateUnknown)
		return
	}
	value, err := parseObservedValue(string(output), number)
	if err != nil {
		n.publishError(number, "state command returned an invalid number")
		n.MqttClient.Publish(number.Topic+"/"+NumberStateSuffix, n.publishQOS, false, NumberStateUnknown)
		return
	}
	n.MqttClient.Publish(number.Topic+"/"+NumberStateSuffix, n.publishQOS, false, formatNumber(value))
}

func (n *NumberWorker) apply(number config.Number, payload string) {
	lock := n.locks[number.Topic]
	lock.Lock()
	defer lock.Unlock()
	if n.ctx.Err() != nil {
		return
	}
	value, err := parseCommandValue(payload, number)
	if err != nil {
		n.publishError(number, "invalid value: "+err.Error())
		return
	}
	args := append(append([]string(nil), number.Command.Arguments...), formatNumber(value))
	_, err = n.Executor.ExecuteCommandWithContext(number.Command.Name, args, n.ctx)
	if err != nil {
		if n.ctx.Err() != nil {
			return
		}
		zap.L().Warn("Number command failed", zap.String("topic", number.Topic), zap.Error(err))
		n.publishError(number, "command failed")
		return
	}
	n.publishStateLocked(number)
}

func parseObservedValue(payload string, number config.Number) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(payload), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < number.Min || value > number.Max {
		return 0, errors.New("not a finite number within bounds")
	}
	return value, nil
}

func parseCommandValue(payload string, number config.Number) (float64, error) {
	value, err := parseObservedValue(payload, number)
	if err != nil {
		return 0, err
	}
	steps := (value - number.Min) / number.Step
	if math.Abs(steps-math.Round(steps)) > 1e-8 {
		return 0, fmt.Errorf("not aligned to step %s", formatNumber(number.Step))
	}
	return value, nil
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func (n *NumberWorker) publishError(number config.Number, message string) {
	n.MqttClient.Publish(number.Topic+"/"+NumberErrorSuffix, n.publishQOS, false, message)
}

func (n *NumberWorker) Close(timeout time.Duration) error {
	n.mu.Lock()
	n.closed = true
	if n.cancel != nil {
		n.cancel()
	}
	n.mu.Unlock()
	for _, number := range n.configs {
		n.MqttClient.Unsubscribe(number.Topic)
	}
	done := make(chan struct{})
	go func() {
		n.tasks.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		return errors.New("timeout exceeded")
	}
}
