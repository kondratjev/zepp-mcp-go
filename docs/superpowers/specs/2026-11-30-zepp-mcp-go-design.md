# Zepp MCP Server (Go) — Design

Status: approved for implementation (apptoken-only).

## Goal

Read-only MCP for Zepp/Amazfit health data: activity, sleep, heart rate, workouts, body composition, trends and export.

## Constraints

- Unofficial cloud API; apptoken from `user.huami.com` cookie.
- No password login, no writes, no Bluetooth.
- One `apptoken` per profile; config at `~/.zepp-mcp/config.json`, 0600, optional AES-256-GCM via `ZEPP_CONFIG_KEY`.
- Go 1.27.4; only `modelcontextprotocol/go-sdk` and `golang.org/x/sync`.
- stdio default; stateless Streamable HTTP at `/mcp` when `PORT` is set; `/healthz`.
- Profiles via `X-MCP-User`, stdio uses `default`.

## API

Base by region:

- global `https://api-mifit.huami.com`
- eu `https://api-mifit-de2.zepp.com`
- us `https://api-mifit-us2.zepp.com`

Weight API `https://api-mifit.zepp.com`. Headers: `apptoken`, `appPlatform: web`, `appname: com.xiaomi.hm.health`.

Endpoints:

- `GET /v1/data/band_data.json?query_type=summary&device_type=android_phone&userid=...&from_date=...&to_date=...`
- `GET /v1/data/band_data.json?query_type=detail&device_type=android_phone&userid=...&from_date=...&to_date=...`
- `GET /v1/sport/run/history.json?limit=100`
- `GET /v1/sport/run/detail.json?trackid=...&source=...`
- `GET https://api-mifit.zepp.com/users/{uid}/members/-1/weightRecords?limit=200`

Band summary `data[].summary` is a dict, base64 JSON, or `k=v` text. Daily keys: `stp.ttl/dis/cal`; sleep keys `slp.st/ed/dp/lt/wk/rn/ss/rhr`. Detail `data[].data_hr` is base64 bytes, index = minute.

## Data model

- Daily: date, steps, distance_m, active_kcal.
- Sleep: start/end, duration, deep/light/rem/awake minutes, score, resting HR.
- HeartRate: timestamp, bpm, sample_type (`resting`/`passive`).
- Workout: id, source, type, start/end, duration, distance, calories, avg/max HR, pace, cadence, steps, ascent/descent, stride, forefoot ratio and power.
- Device: MAC, name, model, serial, firmware, hardware, active state and last sync.
- WorkoutTrack: decimated GPS point list with timestamp, altitude, heart rate, cadence and power; GPX export uses the full track.
- Body: timestamp, weight_kg, bmi, fat %, muscle %, water %, bone kg, visceral fat, BMR, metabolic age.
- Snapshot: profile, dailies, sleeps, heart rates, workouts, body, fetched_at, raw.

## Tools (34)

`check_auth_status`, `setup_credentials`, `get_profile`, `get_daily_summary`, `get_daily_health`, `get_sleep`, `get_sleep_breathing`, `get_heart_rate`, `get_hrv`, `get_respiratory_rate`, `get_readiness`, `get_body_charge`, `list_workouts`, `get_workout_detail`, `get_workout_analytics`, `list_devices`, `get_workout_track`, `export_workout_gpx`, `get_stress`, `get_training_load`, `get_sport_load`, `get_vo2_max`, `get_spo2`, `get_pai`, `get_skin_temperature`, `get_health_events`, `get_body_measurements`, `get_body_composition_summary`, `get_trend`, `get_recovery_trend`, `compare_periods`, `get_raw_collection`, `refresh_sync`, `export_data`.

Stress, training load, sport load, VO2 max and recovery metrics come from the Zepp v1/v2 event endpoints and WatchSportStatistics and use iOS app headers. Readiness `skinTempCalibrated` and SDNN units remain marked unverified; ODI is not a medical diagnosis.

`get_trend` metrics: steps, distance_m, active_kcal, sleep_minutes, resting_hr, weight_kg, body_fat_pct, muscle_pct.
`get_recovery_trend` metrics: readiness_score, hrv_rmssd_ms, hrv_sdnn_ms, respiratory_rate, body_charge, or all.

## Cache

Snapshot 5 minutes, `refresh_sync` bypasses. Token validation on first read. Errors are stable JSON envelopes.

## Security

Never return apptoken, never log URLs or headers. Redact recursively. Transport errors strip URL. Token stored 0600, optional AES-GCM. Read-only.
