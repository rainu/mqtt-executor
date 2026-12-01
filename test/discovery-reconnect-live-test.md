# Steam Deck MQTT reconnect validation

Date: 2026-12-01
Fix under test: `159610ec12ed392453a7645b0e130caee4ad15d8` (PR #7).

## Deployment

- Built Linux amd64 with CGO disabled and stripped debug symbols.
- SHA-256: `9e603af88fbffdca07741fbd15cb1361982f6997fc364821ca037bb20cb79593`.
- Kept a copy of the previous executable before atomic replacement.
- Restarted only the device's existing user service. The running executable matched the build hash.

## Live test

An independent MQTT subscriber observed the two exact device discovery topics and their state topics. A short-lived MQTT connection using the executor's existing client ID caused the broker to close only that client's previous connection. The test client disconnected immediately, leaving the existing executor process to reconnect.

Both cycles passed:

- Received `homeassistant/number/steamdeck_Lautstaerke/config` and `homeassistant/switch/steamdeck_Stumm/config` again after each disconnect.
- Both discovery payloads identified the expected device and were non-retained.
- Both state topics were received again: volume `50`, mute `0`.
- Observed all required messages within 0.08 seconds and 0.07 seconds, respectively.
- Executor PID stayed unchanged across both cycles; service remained active with zero automatic restarts.
- Journal showed connection loss, discovery initialization, and worker reinitialization for both cycles.
- No command payloads were sent to change audio settings.

Broker and Home Assistant were not restarted. This validates client reconnect recovery, not a real broker restart or Home Assistant frontend rendering. No PC deployment was performed.
