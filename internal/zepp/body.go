package zepp

import (
	"context"
	"errors"
	"net/url"
	"sort"
)

func (c *Client) body(ctx context.Context) ([]Body, map[string]any, error) {
	if c.creds.UserID == "" {
		return nil, nil, errors.New("zepp: user id is required for body measurements")
	}
	u := c.creds.WeightAPI + "/users/" + url.PathEscape(c.creds.UserID) + "/members/-1/weightRecords?limit=200"
	var out map[string]any
	if err := c.getJSON(ctx, u, &out); err != nil {
		return nil, nil, err
	}
	list, _ := out["items"].([]any)
	items := make([]Body, 0, len(list))
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ts := parseTime(m["generatedTime"])
		if ts.IsZero() {
			continue
		}
		summary, _ := m["summary"].(map[string]any)
		b := Body{
			Timestamp:    ts,
			Date:         ts.In(c.loc).Format("2006-01-02"),
			WeightKg:     number(summary["weight"]),
			BMI:          number(summary["bmi"]),
			BodyFatPct:   number(summary["fatRate"]),
			MusclePct:    number(summary["muscleRate"]),
			WaterPct:     number(summary["bodyWaterRate"]),
			BoneMassKg:   number(summary["boneMass"]),
			VisceralFat:  integer(summary["visceralFat"]),
			BMR:          integer(summary["metabolism"]),
			MetabolicAge: integer(summary["muscleAge"]),
		}
		if b.WeightKg > 0 {
			items = append(items, b)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Timestamp.After(items[j].Timestamp) })
	return items, out, nil
}
