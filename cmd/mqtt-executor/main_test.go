package main

import (
	"testing"

	MQTT "github.com/eclipse/paho.mqtt.golang"
	"github.com/rainu/mqtt-executor/internal/mqtt"
	"github.com/rainu/mqtt-executor/internal/mqtt/config"
)

type discoveryClient struct {
	MQTT.Client
	topics   []string
	retained []bool
}

func (c *discoveryClient) Publish(topic string, qos byte, retained bool, payload interface{}) MQTT.Token {
	c.topics = append(c.topics, topic)
	c.retained = append(c.retained, retained)
	return nil
}

func TestDiscoveryPublishedOnInitialConnectAndReconnect(t *testing.T) {
	oldConfig := Config
	defer func() { Config = oldConfig; trigger = mqtt.Trigger{}; numberWorker = mqtt.NumberWorker{} }()

	enabled, name, id, prefix := true, "Deck", "deck", "homeassistant/"
	Config = applicationConfig{
		HomeassistantEnable: &enabled, DeviceName: &name, DeviceId: &id,
		HomeassistantTopic: &prefix,
		TopicConfigurations: config.TopicConfigurations{Number: []config.Number{
			{Name: "Volume", Topic: "deck/volume", Min: 0, Max: 100},
		}},
	}
	trigger = mqtt.Trigger{}
	numberWorker = mqtt.NumberWorker{}
	client := &discoveryClient{}

	handleOnConnection(client) // first connection, before workers initialize
	if len(client.topics) != 1 {
		t.Fatalf("initial discovery count = %d, want 1", len(client.topics))
	}
	trigger.Initialise(0, 0, nil)
	handleOnConnection(client) // reconnect
	if len(client.topics) != 2 || client.topics[0] != client.topics[1] {
		t.Fatalf("discovery topics after reconnect = %v", client.topics)
	}
	if client.topics[0] != "homeassistant/number/deck_Volume/config" {
		t.Errorf("unexpected discovery topic: %s", client.topics[0])
	}
	for _, retained := range client.retained {
		if retained {
			t.Error("discovery unexpectedly retained")
		}
	}
}

func TestDiscoveryDisabledOnConnect(t *testing.T) {
	oldConfig := Config
	defer func() { Config = oldConfig; trigger = mqtt.Trigger{} }()
	enabled := false
	Config.HomeassistantEnable = &enabled
	trigger = mqtt.Trigger{}
	client := &discoveryClient{}
	handleOnConnection(client)
	if len(client.topics) != 0 {
		t.Fatalf("published with discovery disabled: %v", client.topics)
	}
}
