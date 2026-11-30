package zepp

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	lang, country := "en_US", "US"
	switch c.creds.Region {
	case "cn":
		lang, country = "zh_CN", "CN"
	case "eu":
		country = "DE"
	}
	params := url.Values{
		"appid":             {"2882303761517383915"},
		"channel":           {"play"},
		"enableMultiDevice": {"true"},
		"device_type":       {"android_phone"},
		"cv":                {"151262_8.7.1-play"},
		"device":            {"android_33"},
		"v":                 {"2.0"},
		"lang":              {lang},
		"country":           {country},
	}
	u := strings.TrimRight(c.creds.WeightAPI, "/") + "/users/" + url.PathEscape(c.creds.UserID) + "/devices?" + params.Encode()
	var out map[string]any
	if err := c.getJSONWithHeaders(ctx, u, &out, deepHeaders(c.loc)); err != nil {
		return nil, err
	}
	var devices []Device
	for _, raw := range responseItems(out) {
		d := Device{
			MAC:    text(raw["macAddress"]),
			Name:   firstText(raw["deviceName"], raw["name"], raw["model"]),
			Model:  text(raw["model"]),
			Active: truthy(raw["activeStatus"]) || truthy(raw["active"]),
		}
		d.LastSyncAt = parseTime(pick(raw["lastSyncTime"], raw["lastDevicePAIDataSyncTime"]))
		if extra, ok := raw["additionalInfo"].(string); ok && strings.HasPrefix(strings.TrimSpace(extra), "{") {
			var info map[string]any
			if json.Unmarshal([]byte(extra), &info) == nil {
				d.Serial = firstText(info["sn"], info["serialNumber"])
				d.Firmware = firstText(info["productVersion"], info["firmwareVersion"])
				d.Hardware = text(info["hardwareVersion"])
				if d.Model == "" {
					d.Model = text(info["productId"])
				}
			}
		}
		devices = append(devices, d)
	}
	return devices, nil
}

func (c *Client) WorkoutTrack(ctx context.Context, trackID, source string, start time.Time) (WorkoutTrack, error) {
	detail, err := c.WorkoutDetail(ctx, trackID, source)
	if err != nil {
		return WorkoutTrack{}, err
	}
	if start.IsZero() {
		if sec, err := strconv.ParseInt(trackID, 10, 64); err == nil && sec > 1_000_000_000 {
			start = time.Unix(sec, 0).UTC()
		}
	}
	track := ParseWorkoutTrack(detail, trackID, source, start)
	if len(track.Points) == 0 {
		return WorkoutTrack{}, errors.New("zepp: workout has no track points")
	}
	return track, nil
}

func ParseWorkoutTrack(detail map[string]any, trackID, source string, start time.Time) WorkoutTrack {
	data, _ := detail["data"].(map[string]any)
	if data == nil {
		data = detail
	}
	track := WorkoutTrack{TrackID: trackID, Source: source, StartAt: start}
	gps := parseGPS(data["longitude_latitude"])
	times := cumulative(parseSingle(data["time"]))
	alt := parseSingle(data["altitude"])
	hr := parsePairs(data["heart_rate"])
	cadence := parseTriples(data["gait"], 2)
	power := parsePairs(data["power"])

	count := len(times)
	if count == 0 {
		count = len(gps)
	}
	if count == 0 {
		count = len(hr)
	}
	for i := 0; i < count; i++ {
		elapsed := i
		if i < len(times) {
			elapsed = int(math.Round(times[i]))
		}
		p := TrackPoint{
			ElapsedSeconds: elapsed,
			AltitudeM:      altitudeAt(alt, i),
			HeartRate:      valueAtInt(hr, elapsed),
			Cadence:        valueAtInt(cadence, elapsed),
			PowerW:         valueAtFloat(power, elapsed),
		}
		if !start.IsZero() {
			p.Timestamp = start.Add(time.Duration(elapsed) * time.Second)
		}
		if i < len(gps) {
			p.Latitude, p.Longitude = gps[i][0]/1e8, gps[i][1]/1e8
		}
		if p.Latitude != 0 || p.Longitude != 0 {
			track.HasGPS = true
		}
		track.Points = append(track.Points, p)
	}
	if raw := firstText(data["distance"], data["dis"]); raw != "" {
		track.Distance, _ = strconv.ParseFloat(raw, 64)
	}
	return track
}

func (t WorkoutTrack) GPX() (string, error) {
	if !t.HasGPS {
		return "", errors.New("zepp: workout has no GPS track")
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<gpx version="1.1" creator="zepp-mcp-go" xmlns="http://www.topografix.com/GPX/1/1">` + "\n")
	b.WriteString("<trk><name>zepp workout " + xmlEscape(t.TrackID) + "</name><trkseg>\n")
	for _, p := range t.Points {
		if p.Latitude == 0 && p.Longitude == 0 {
			continue
		}
		b.WriteString(`<trkpt lat="` + strconv.FormatFloat(p.Latitude, 'f', 7, 64) + `" lon="` + strconv.FormatFloat(p.Longitude, 'f', 7, 64) + `">`)
		if p.AltitudeM != 0 {
			b.WriteString("<ele>" + strconv.FormatFloat(p.AltitudeM, 'f', 1, 64) + "</ele>")
		}
		if !p.Timestamp.IsZero() {
			b.WriteString("<time>" + p.Timestamp.Format(time.RFC3339) + "</time>")
		}
		if p.HeartRate > 0 || p.Cadence > 0 || p.PowerW > 0 {
			b.WriteString("<extensions>")
			if p.HeartRate > 0 {
				b.WriteString("<hr>" + strconv.Itoa(p.HeartRate) + "</hr>")
			}
			if p.Cadence > 0 {
				b.WriteString("<cad>" + strconv.Itoa(p.Cadence) + "</cad>")
			}
			if p.PowerW > 0 {
				b.WriteString("<power>" + strconv.FormatFloat(p.PowerW, 'f', 1, 64) + "</power>")
			}
			b.WriteString("</extensions>")
		}
		b.WriteString("</trkpt>\n")
	}
	b.WriteString("</trkseg></trk></gpx>\n")
	return b.String(), nil
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func parseGPS(raw any) [][2]float64 {
	var out [][2]float64
	for _, part := range splitSeries(raw) {
		fields := strings.Split(part, ",")
		if len(fields) < 2 {
			continue
		}
		lat, err1 := strconv.ParseFloat(strings.TrimSpace(fields[0]), 64)
		lon, err2 := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64)
		if err1 != nil || err2 != nil {
			continue
		}
		if len(out) > 0 {
			lat += out[len(out)-1][0]
			lon += out[len(out)-1][1]
		}
		out = append(out, [2]float64{lat, lon})
	}
	return out
}

func parseSingle(raw any) []float64 {
	var out []float64
	for _, part := range splitSeries(raw) {
		if v, err := strconv.ParseFloat(part, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func parsePairs(raw any) map[int]float64 {
	out := map[int]float64{}
	elapsed, total := 0.0, 0.0
	for _, part := range splitSeries(raw) {
		fields := strings.Split(part, ",")
		if len(fields) < 2 {
			continue
		}
		dt, err1 := strconv.ParseFloat(strings.TrimSpace(fields[0]), 64)
		v, err2 := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64)
		if err1 != nil || err2 != nil {
			continue
		}
		elapsed += dt
		total += v
		out[int(elapsed)] = total
	}
	return out
}

func parseTriples(raw any, idx int) map[int]float64 {
	out := map[int]float64{}
	elapsed := 0.0
	for _, part := range splitSeries(raw) {
		fields := strings.Split(part, ",")
		if len(fields) <= idx {
			continue
		}
		dt, err1 := strconv.ParseFloat(strings.TrimSpace(fields[0]), 64)
		v, err2 := strconv.ParseFloat(strings.TrimSpace(fields[idx]), 64)
		if err1 != nil || err2 != nil {
			continue
		}
		elapsed += dt
		out[int(elapsed)] = v
	}
	return out
}

func splitSeries(raw any) []string {
	s, ok := raw.(string)
	if !ok {
		return nil
	}
	parts := strings.Split(s, ";")
	out := parts[:0]
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}

func cumulative(values []float64) []float64 {
	out := make([]float64, len(values))
	total := 0.0
	for i, v := range values {
		total += v
		out[i] = total
	}
	return out
}

func altitudeAt(values []float64, i int) float64 {
	if i >= len(values) || values[i] == -2000000 {
		return 0
	}
	return values[i] / 100
}

func valueAtInt(values map[int]float64, elapsed int) int {
	best := -1
	last := 0.0
	for t, v := range values {
		if t <= elapsed && t >= best {
			best, last = t, v
		}
	}
	return int(math.Round(last))
}

func valueAtFloat(values map[int]float64, elapsed int) float64 {
	best := -1
	last := 0.0
	for t, v := range values {
		if t <= elapsed && t >= best {
			best, last = t, v
		}
	}
	return last
}

func pick(values ...any) any {
	for _, v := range values {
		if v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			return v
		}
	}
	return nil
}

func firstText(values ...any) string {
	return text(pick(values...))
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "1" || strings.EqualFold(x, "true")
	}
	return number(v) != 0
}
