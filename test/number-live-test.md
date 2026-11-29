# Number live integration test (2026-11-29)

Tested the PR #5 Linux/amd64 binary in a regular desktop user session against
an existing MQTT broker and Home Assistant instance, with dedicated test topics
and device IDs. No existing executor was
replaced and no system packages, services or automations were changed.

## Findings and corrections

Using two Number entries exposed two defects absent from the original
single-entry tests:

- With this module's Go 1.14 language semantics, asynchronous initial and
  reconnect reads captured the range variable; only the last entry was read.
  Each task now binds its own configuration.
- The race detector then caught concurrent reads/writes of the per-topic lock
  map during initialization. All locks are now populated before subscribing
  or launching workers.

The regression test failed on the original implementation, then passed after
the fix. The full tests, race tests, vet, and 20 repeated race-enabled
multi-entry regression runs passed.

## End-to-end evidence

- MQTT discovery created two Number entities with min=0, max=100, step=1,
  unit=%, plus the availability sensor; both Numbers reported initial value 40.
- Home Assistant's number.set_value service wrote 35, 67, 0, 100 and 40 to a
  file-backed Number. Each write was independently verified in the desktop
  file/write log and reported back by Home Assistant.
- The second Number accessed the actual PipeWire session through wpctl.
  Home Assistant requested the existing volume (40%), the command executed,
  and the actual readback remained 40%. The test wrapper rejected requests
  for any other volume, so there was no audible volume change. This confirms
  session access and a real command write, not an audible level-change test.
- Raw MQTT values 101, -1, 35.5, nan and a shell-like payload were rejected
  with error messages, without additional command writes or injection.
- An external file change to 55 appeared in Home Assistant via periodic reads.
  Invalid file contents reset the state to unknown; restoring 40 recovered it.
- The temporary process was stopped, the three discovery definitions removed,
  and the absence of all test entities confirmed. Desktop volume was unchanged.

Reconnect behavior is covered by the regression test, not by a broker restart.
No Home Assistant frontend/browser interaction or persistent deployment was tested.
