package hassio

import (
	"encoding/json"
	"testing"

	"github.com/rainu/mqtt-executor/internal/mqtt/config"
)

func TestNumberDiscoveryPayload(t *testing.T) {
	client := Client{DeviceName: "Desk", DeviceId: "device1", TopicPrefix: "homeassistant/"}
	availability := &config.Availability{Topic: "tele/device1/status"}
	number := config.Number{
		Name: "Volume", Topic: "cmnd/device1/volume", Icon: "mdi:volume-high",
		Min: 0, Max: 100, Step: 1, Unit: "%",
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(client.generateNumberPayload(availability, number), &payload); err != nil {
		t.Fatal(err)
	}
	expected := map[string]interface{}{
		"name": "Volume", "uniq_id": "device1_Volume_number",
		"cmd_t": number.Topic, "stat_t": number.Topic + "/VALUE",
		"payload_reset": "UNKNOWN", "min": float64(0), "max": float64(100),
		"step": float64(1), "unit_of_meas": "%", "avty_t": availability.Topic,
	}
	for key, want := range expected {
		if got := payload[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	device, ok := payload["dev"].(map[string]interface{})
	if !ok || device["name"] != "Desk" {
		t.Fatalf("wrong device metadata: %v", payload["dev"])
	}
}

func TestFriendlyNameDiscoveryTopicComponent(t *testing.T) {
	cases := map[string]string{
		"Volume":        "Volume",
		"Lautstärke":    "Lautstaerke",
		"Lauter um 5 %": "Lauter_um_5",
		"Leiser um 5 %": "Leiser_um_5",
		"Ärger / Öl":    "Aerger_Oel",
	}
	for input, want := range cases {
		if got := friendlyName(input); got != want {
			t.Errorf("friendlyName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLocalizedNumberDiscoveryPayload(t *testing.T) {
	client := Client{DeviceName: "rainu PC", DeviceId: "rainu-pc", TopicPrefix: "homeassistant/"}
	number := config.Number{Name: "Lautstärke", Topic: "cmnd/rainu-pc/audio/volume", Min: 0, Max: 100, Step: 1}
	var payload map[string]interface{}
	if err := json.Unmarshal(client.generateNumberPayload(nil, number), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["name"] != "Lautstärke" {
		t.Errorf("display name = %v", payload["name"])
	}
	if payload["uniq_id"] != "rainu-pc_Lautstaerke_number" {
		t.Errorf("unique id = %v", payload["uniq_id"])
	}
}

func TestNumericSwitchDiscoveryPayload(t *testing.T) {
	client := Client{DeviceName: "rainu PC", DeviceId: "rainu-pc", TopicPrefix: "homeassistant/"}
	number := config.Number{Name: "Stumm", Topic: "cmnd/rainu-pc/audio/mute", Min: 0, Max: 1, Step: 1, AsSwitch: true}
	var payload map[string]interface{}
	if err := json.Unmarshal(client.generateNumericSwitchPayload(nil, number), &payload); err != nil {
		t.Fatal(err)
	}
	expected := map[string]interface{}{
		"name": "Stumm", "uniq_id": "rainu-pc_Stumm_switch",
		"cmd_t": number.Topic, "stat_t": number.Topic + "/VALUE",
		"payload_on": "1", "payload_off": "0",
		"state_on": "1", "state_off": "0",
	}
	for key, want := range expected {
		if got := payload[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}
