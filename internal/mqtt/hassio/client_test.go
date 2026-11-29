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
