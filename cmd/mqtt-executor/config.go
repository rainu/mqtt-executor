package main

import (
	"flag"
	"fmt"
	"github.com/denisbrodbeck/machineid"
	MQTT "github.com/eclipse/paho.mqtt.golang"
	internalConf "github.com/rainu/mqtt-executor/internal/mqtt/config"
	"go.uber.org/zap"
	"io"
	"io/ioutil"
	"os"
	"strings"
)

type applicationConfig struct {
	Broker       *string
	SubscribeQOS *int
	PublishQOS   *int
	Username     *string
	Password     *string
	PasswordFile *string
	ClientId     *string
	DeviceName   *string
	DeviceId     *string

	HomeassistantEnable *bool
	HomeassistantTopic  *string

	TopicConfigFile     *string
	TopicConfigurations internalConf.TopicConfigurations
}

var Config applicationConfig

func LoadConfig() {
	deviceId, _ := machineid.ID()
	if len(deviceId) > 8 {
		deviceId = deviceId[:8]
	}

	Config = applicationConfig{
		Broker:       flag.String("broker", "", "The broker URI. ex: tcp://127.0.0.1:1883"),
		SubscribeQOS: flag.Int("sub-qos", 1, "The Quality of Service for subscription 0,1,2 (default 1)"),
		PublishQOS:   flag.Int("pub-qos", 1, "The Quality of Service for publishing 0,1,2 (default 1)"),
		Username:     flag.String("user", "", "The User (optional)"),
		Password:     flag.String("password", "", "The password (optional)"),
		PasswordFile: flag.String("password-file", "", "Read password from a file instead of process arguments (optional)"),
		ClientId:     flag.String("client-id", "mqtt-executor", "The ClientID (optional)"),
		DeviceName:   flag.String("device-name", fmt.Sprintf("MQTTExecutor - %s", deviceId), "The name of this device (optional)"),
		DeviceId:     flag.String("device-id", deviceId, "A unique device id (optional)"),

		HomeassistantEnable: flag.Bool("home-assistant", false, "Enable home assistant support (optional)"),
		HomeassistantTopic:  flag.String("ha-discovery-prefix", "homeassistant/", "The mqtt topic prefix for homeassistant's discovery (optional)"),
		TopicConfigFile:     flag.String("config", "./config.json", "The topic configuration file"),
	}
	flag.Parse()

	var passwordSet, passwordFileSet bool
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "password" {
			passwordSet = true
		}
		if f.Name == "password-file" {
			passwordFileSet = true
		}
	})
	if passwordSet && passwordFileSet {
		zap.L().Fatal("Use either -password or -password-file, not both")
	}
	if passwordFileSet && *Config.PasswordFile == "" {
		zap.L().Fatal("Password file path is empty")
	}
	password, err := resolvePassword(*Config.Password, *Config.PasswordFile)
	if err != nil {
		zap.L().Fatal("Invalid password configuration", zap.Error(err))
	}
	*Config.Password = password

	if *Config.Broker == "" {
		zap.L().Fatal("Broker is missing!")
	}
	if *Config.SubscribeQOS != 0 && *Config.SubscribeQOS != 1 && *Config.SubscribeQOS != 2 {
		zap.L().Fatal("Invalid qos level!")
	}
	if *Config.PublishQOS != 0 && *Config.PublishQOS != 1 && *Config.PublishQOS != 2 {
		zap.L().Fatal("Invalid qos level!")
	}
	if *Config.DeviceId == "" {
		zap.L().Fatal("Invalid device id!")
	}
	if *Config.TopicConfigFile == "" {
		zap.L().Fatal("Topic configuration file is missing!")
	} else {
		configuration, err := internalConf.LoadTopicConfiguration(*Config.TopicConfigFile, *Config.DeviceId)
		if err != nil {
			zap.L().Fatal("Error while read topic configuration: %s", zap.Error(err))
		}
		Config.TopicConfigurations = configuration
	}
}

func (c *applicationConfig) GetMQTTOpts(
	onConn MQTT.OnConnectHandler,
	onLost MQTT.ConnectionLostHandler) *MQTT.ClientOptions {

	opts := MQTT.NewClientOptions()

	opts.AddBroker(*c.Broker)
	if *c.Username != "" {
		opts.SetUsername(*c.Username)
	}
	if *c.Password != "" {
		opts.SetPassword(*c.Password)
	}
	if *c.ClientId != "" {
		opts.SetClientID(*c.ClientId)
	}

	if c.TopicConfigurations.Availability != nil {
		opts.WillEnabled = true
		opts.WillRetained = true
		opts.WillQos = byte(*c.PublishQOS)
		opts.WillPayload = []byte(c.TopicConfigurations.Availability.Payload.Unavailable)
		opts.WillTopic = c.TopicConfigurations.Availability.Topic
	}

	opts.SetOnConnectHandler(onConn)
	opts.SetConnectionLostHandler(onLost)

	return opts
}

// resolvePassword never includes file contents or filesystem errors in its errors.
// One final LF or CRLF is accepted for files created with ordinary text tools;
// leading and trailing spaces are part of the password.
func resolvePassword(password, path string) (string, error) {
	if path == "" {
		return password, nil
	}
	if password != "" {
		return "", fmt.Errorf("password and password-file are mutually exclusive")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot open password file")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("password file must be a regular file")
	}
	const maxSize = 65536
	content, err := ioutil.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return "", fmt.Errorf("cannot read password file")
	}
	if len(content) > maxSize {
		return "", fmt.Errorf("password file is too large")
	}
	value := string(content)
	if strings.HasSuffix(value, "\n") {
		value = strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
	}
	if value == "" || strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("password file must contain one non-empty line")
	}
	return value, nil
}
