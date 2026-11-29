package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"
)

type TopicConfigurations struct {
	Availability *Availability `json:"availability,omitempty"`
	Trigger      []Trigger     `json:"trigger"`
	Number       []Number      `json:"number"`
	Sensor       []Sensor      `json:"sensor"`
	MultiSensor  []MultiSensor `json:"multi_sensor"`
}

type Availability struct {
	Topic   string              `json:"topic"`
	Payload availabilityPayload `json:"payload"`
}
type availabilityPayload struct {
	Available   string `json:"available"`
	Unavailable string `json:"unavailable"`
}

type Trigger struct {
	Name    string  `json:"name"`
	Topic   string  `json:"topic"`
	Icon    string  `json:"icon"`
	Command Command `json:"command"`
}

// Number accepts a numeric MQTT payload and reports the observed value.
type Number struct {
	Name          string   `json:"name"`
	Topic         string   `json:"topic"`
	Icon          string   `json:"icon,omitempty"`
	Unit          string   `json:"unit,omitempty"`
	Min           float64  `json:"min"`
	Max           float64  `json:"max"`
	Step          float64  `json:"step,omitempty"`
	AsSwitch      bool     `json:"as_switch,omitempty"`
	Command       Command  `json:"command"`
	StateCommand  Command  `json:"state_command"`
	StateInterval Interval `json:"state_interval,omitempty"`
}

type GeneralSensor struct {
	ResultTopic string   `json:"topic"`
	Retained    bool     `json:"retained"`
	Interval    Interval `json:"interval"`
	Command     Command  `json:"command"`
}

type Sensor struct {
	GeneralSensor

	Name string `json:"name"`
	Unit string `json:"unit"`
	Icon string `json:"icon"`
}

type MultiSensor struct {
	GeneralSensor

	Values []MultiSensorValue `json:"values"`
}

type MultiSensorValue struct {
	Name     string `json:"name"`
	Template string `json:"template"`
	Unit     string `json:"unit"`
	Icon     string `json:"icon"`
}

type Command struct {
	Name      string   `json:"name"`
	Arguments []string `json:"arguments"`
}

func LoadTopicConfiguration(configFilePath, deviceId string) (TopicConfigurations, error) {
	configFile, err := os.Open(configFilePath)
	if err != nil {
		return TopicConfigurations{}, fmt.Errorf("error while opening topic configuration file: %w", err)
	}
	defer configFile.Close()

	var topicConfig TopicConfigurations
	err = json.NewDecoder(configFile).Decode(&topicConfig)
	if err != nil {
		return TopicConfigurations{}, fmt.Errorf("could not read topic configuration file: %w", err)
	}

	err = topicConfig.validate()
	if err != nil {
		return TopicConfigurations{}, fmt.Errorf("invalid config: %w", err)
	}

	//replace DEVICE_ID
	if topicConfig.Availability != nil {
		topicConfig.Availability.Topic = strings.Replace(topicConfig.Availability.Topic, "__DEVICE_ID__", deviceId, -1)
		if topicConfig.Availability.Payload.Available == "" {
			topicConfig.Availability.Payload.Available = "Online"
		}
		if topicConfig.Availability.Payload.Unavailable == "" {
			topicConfig.Availability.Payload.Unavailable = "Offline"
		}
	}
	for i := range topicConfig.Trigger {
		topicConfig.Trigger[i].Topic = strings.Replace(topicConfig.Trigger[i].Topic, "__DEVICE_ID__", deviceId, -1)
	}
	for i := range topicConfig.Number {
		topicConfig.Number[i].Topic = strings.Replace(topicConfig.Number[i].Topic, "__DEVICE_ID__", deviceId, -1)
	}
	for i := range topicConfig.Sensor {
		topicConfig.Sensor[i].ResultTopic = strings.Replace(topicConfig.Sensor[i].ResultTopic, "__DEVICE_ID__", deviceId, -1)
	}
	for i := range topicConfig.MultiSensor {
		topicConfig.MultiSensor[i].ResultTopic = strings.Replace(topicConfig.MultiSensor[i].ResultTopic, "__DEVICE_ID__", deviceId, -1)
	}

	return topicConfig, nil
}

func (t *TopicConfigurations) Sensors() []GeneralSensor {
	sensors := make([]GeneralSensor, 0, len(t.Sensor)+len(t.MultiSensor))
	for _, sensor := range t.Sensor {
		sensors = append(sensors, sensor.GeneralSensor)
	}
	for _, sensor := range t.MultiSensor {
		sensors = append(sensors, sensor.GeneralSensor)
	}
	return sensors
}

func (t *TopicConfigurations) validate() error {
	if t.Availability != nil {
		if err := checkTopicName(t.Availability.Topic); err != nil {
			return fmt.Errorf("invalid availability topic: %w", err)
		}
	}

	sensorNames := map[string]bool{}
	for i, sensor := range t.Sensor {
		if err := validateSensor(sensor); err != nil {
			return fmt.Errorf("invalid sensor (#%d): %w", i, err)
		}

		if _, exists := sensorNames[sensor.Name]; exists {
			return fmt.Errorf("invalid sensor (#%d): sensor with this name already exists", i)
		}
		sensorNames[sensor.Name] = true
	}

	for i, sensor := range t.MultiSensor {
		if err := validateMultiSensor(sensor); err != nil {
			return fmt.Errorf("invalid multi sensor (#%d): %w", i, err)
		}

		for _, multiSensorValue := range sensor.Values {
			if _, exists := sensorNames[multiSensorValue.Name]; exists {
				return fmt.Errorf("invalid multi sensor (#%d): sensor with this name already exists", i)
			}
			sensorNames[multiSensorValue.Name] = true
		}
	}

	triggerNames := map[string]bool{}
	for i, trigger := range t.Trigger {
		if err := validateTrigger(trigger); err != nil {
			return fmt.Errorf("invalid trigger (#%d): %w", i, err)
		}

		if _, exists := triggerNames[trigger.Name]; exists {
			return fmt.Errorf("invalid trigger (#%d): trigger with this name already exists", i)
		}
		triggerNames[trigger.Name] = true
	}

	numberNames := map[string]bool{}
	commandTopics := map[string]bool{}
	for _, trigger := range t.Trigger {
		commandTopics[trigger.Topic] = true
	}
	for i := range t.Number {
		number := &t.Number[i]
		if number.Step == 0 {
			number.Step = 1
		}
		if err := validateNumber(*number); err != nil {
			return fmt.Errorf("invalid number (#%d): %w", i, err)
		}
		if commandTopics[number.Topic] {
			return fmt.Errorf("invalid number (#%d): command topic already used", i)
		}
		commandTopics[number.Topic] = true
		if numberNames[number.Name] {
			return fmt.Errorf("invalid number (#%d): number with this name already exists", i)
		}
		numberNames[number.Name] = true
	}

	return nil
}

func validateNumber(number Number) error {
	if number.Name == "" {
		return errors.New("name must not be empty")
	}
	if err := checkTopicName(number.Topic); err != nil {
		return fmt.Errorf("invalid topic: %w", err)
	}
	if math.IsNaN(number.Min) || math.IsInf(number.Min, 0) ||
		math.IsNaN(number.Max) || math.IsInf(number.Max, 0) || number.Max <= number.Min {
		return errors.New("max must be greater than min")
	}
	if math.IsNaN(number.Step) || math.IsInf(number.Step, 0) || number.Step <= 0 || number.Step > number.Max-number.Min {
		return errors.New("step must be positive and no greater than range")
	}
	if time.Duration(number.StateInterval) < 0 {
		return errors.New("state_interval must not be negative")
	}
	if number.AsSwitch && (number.Min != 0 || number.Max != 1 || number.Step != 1) {
		return errors.New("as_switch requires min=0, max=1 and step=1")
	}
	if number.Command.Name == "" || number.StateCommand.Name == "" {
		return errors.New("command and state_command names must not be empty")
	}
	return nil
}

func validateSensor(sensor Sensor) error {
	if sensor.Name == "" {
		return errors.New("name must not be empty")
	}
	if time.Duration(sensor.Interval).Nanoseconds() == 0 {
		return errors.New("invalid duration")
	}
	if err := checkTopicName(sensor.ResultTopic); err != nil {
		return fmt.Errorf("invalid topic: %w", err)
	}
	if sensor.Command.Name == "" {
		return errors.New("command name must not be empty")
	}
	return nil
}

func validateMultiSensor(sensor MultiSensor) error {
	for _, multiSensorValue := range sensor.Values {
		if multiSensorValue.Name == "" {
			return errors.New("name must not be empty")
		}
		if multiSensorValue.Template == "" {
			return errors.New("template must not be empty")
		}
	}
	if time.Duration(sensor.Interval).Nanoseconds() == 0 {
		return errors.New("invalid duration")
	}
	if err := checkTopicName(sensor.ResultTopic); err != nil {
		return fmt.Errorf("invalid topic: %w", err)
	}
	if sensor.Command.Name == "" {
		return errors.New("command name must not be empty")
	}
	return nil
}

func validateTrigger(trigger Trigger) error {
	if trigger.Name == "" {
		return errors.New("name must not be empty")
	}
	if err := checkTopicName(trigger.Topic); err != nil {
		return fmt.Errorf("invalid topic: %w", err)
	}
	if trigger.Command.Name == "" {
		return errors.New("command name must not be empty")
	}
	return nil
}

var topicRegex = regexp.MustCompile(`^[a-zA-Z0-9_/]*$`)

func checkTopicName(topic string) error {
	if strings.Trim(topic, " ") == "" {
		return errors.New("must not be empty")
	}
	if !topicRegex.MatchString(topic) {
		return errors.New("invalid character")
	}

	return nil
}
