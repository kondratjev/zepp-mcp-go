package zepp

import "time"

const (
	DefaultRegion   = "global"
	DefaultDays     = 2200
	DefaultTimezone = "Local"
)

type Profile struct {
	UserID   string `json:"user_id"`
	Region   string `json:"region"`
	APIBase  string `json:"api_base"`
	Timezone string `json:"timezone"`
}

type Daily struct {
	Date       string  `json:"date"`
	Steps      int64   `json:"steps"`
	DistanceM  float64 `json:"distance_m"`
	ActiveKcal float64 `json:"active_kcal"`
	RestingHR  int     `json:"resting_hr,omitempty"`
}

type Sleep struct {
	Date            string `json:"date"`
	StartAt         string `json:"start_at,omitempty"`
	EndAt           string `json:"end_at,omitempty"`
	DurationMinutes int    `json:"duration_minutes"`
	DeepMinutes     int    `json:"deep_minutes"`
	LightMinutes    int    `json:"light_minutes"`
	REMMinutes      int    `json:"rem_minutes"`
	AwakeMinutes    int    `json:"awake_minutes"`
	WakeCount       int    `json:"wake_count"`
	Score           int    `json:"score,omitempty"`
	RestingHR       int    `json:"resting_hr,omitempty"`
}

type HeartRate struct {
	Timestamp  time.Time `json:"timestamp"`
	Date       string    `json:"date"`
	Minute     int       `json:"minute"`
	BPM        int       `json:"bpm"`
	SampleType string    `json:"sample_type"`
}

type Workout struct {
	ID                          string    `json:"id"`
	Source                      string    `json:"source,omitempty"`
	Type                        string    `json:"type"`
	StartAt                     time.Time `json:"start_at"`
	EndAt                       time.Time `json:"end_at,omitempty"`
	DurationMin                 int       `json:"duration_minutes"`
	DistanceM                   float64   `json:"distance_m,omitempty"`
	CaloriesKcal                float64   `json:"calories_kcal,omitempty"`
	AvgHR                       int       `json:"avg_heart_rate_bpm,omitempty"`
	MaxHR                       int       `json:"max_heart_rate_bpm,omitempty"`
	AvgPaceSecPerKm             float64   `json:"avg_pace_sec_per_km,omitempty"`
	AvgCadence                  float64   `json:"avg_cadence,omitempty"`
	MaxCadence                  float64   `json:"max_cadence,omitempty"`
	TotalSteps                  int64     `json:"total_steps,omitempty"`
	AltitudeAscendM             float64   `json:"altitude_ascend_m,omitempty"`
	AltitudeDescendM            float64   `json:"altitude_descend_m,omitempty"`
	AvgStrideM                  float64   `json:"avg_stride_m,omitempty"`
	ForefootPct                 float64   `json:"forefoot_pct,omitempty"`
	AvgPowerW                   float64   `json:"avg_power_w,omitempty"`
	AerobicTrainingEffect       float64   `json:"aerobic_training_effect,omitempty"`
	AerobicTrainingEffectBand   string    `json:"aerobic_training_effect_band,omitempty"`
	AnaerobicTrainingEffect     float64   `json:"anaerobic_training_effect,omitempty"`
	AnaerobicTrainingEffectBand string    `json:"anaerobic_training_effect_band,omitempty"`
	ExerciseLoad                float64   `json:"exercise_load,omitempty"`
	RPE                         float64   `json:"rpe,omitempty"`
	VO2Max                      float64   `json:"vo2_max,omitempty"`
	SpO2Min                     int       `json:"spo2_min_pct,omitempty"`
	SpO2Max                     int       `json:"spo2_max_pct,omitempty"`
}

type Device struct {
	MAC        string    `json:"mac,omitempty"`
	Name       string    `json:"name,omitempty"`
	Model      string    `json:"model,omitempty"`
	Serial     string    `json:"serial,omitempty"`
	Firmware   string    `json:"firmware,omitempty"`
	Hardware   string    `json:"hardware,omitempty"`
	Active     bool      `json:"active"`
	LastSyncAt time.Time `json:"last_sync_at,omitempty"`
}

type TrackPoint struct {
	ElapsedSeconds int       `json:"elapsed_seconds"`
	Timestamp      time.Time `json:"timestamp"`
	Latitude       float64   `json:"latitude,omitempty"`
	Longitude      float64   `json:"longitude,omitempty"`
	AltitudeM      float64   `json:"altitude_m,omitempty"`
	HeartRate      int       `json:"heart_rate_bpm,omitempty"`
	Cadence        int       `json:"cadence,omitempty"`
	PowerW         float64   `json:"power_w,omitempty"`
}

type WorkoutTrack struct {
	TrackID  string       `json:"track_id"`
	Source   string       `json:"source,omitempty"`
	StartAt  time.Time    `json:"start_at"`
	HasGPS   bool         `json:"has_gps"`
	Points   []TrackPoint `json:"points"`
	Distance float64      `json:"distance_m,omitempty"`
}

type StressReading struct {
	Timestamp time.Time `json:"timestamp"`
	Date      string    `json:"date"`
	Value     int       `json:"value"`
}

type Stress struct {
	Timestamp  time.Time       `json:"timestamp,omitempty"`
	Date       string          `json:"date"`
	Avg        int             `json:"avg"`
	Max        int             `json:"max"`
	Min        int             `json:"min"`
	RelaxedPct int             `json:"relaxed_pct,omitempty"`
	NormalPct  int             `json:"normal_pct,omitempty"`
	MediumPct  int             `json:"medium_pct,omitempty"`
	HighPct    int             `json:"high_pct,omitempty"`
	Readings   []StressReading `json:"readings,omitempty"`
}

type TrainingLoad struct {
	Timestamp      time.Time `json:"timestamp,omitempty"`
	Date           string    `json:"date"`
	ExerciseScore  float64   `json:"exercise_score,omitempty"`
	TotalScore     float64   `json:"total_score,omitempty"`
	TargetScore    float64   `json:"target_score,omitempty"`
	CompletionPct  float64   `json:"completion_pct,omitempty"`
	RecoveryFactor float64   `json:"recovery_factor,omitempty"`
	ATL            float64   `json:"atl,omitempty"`
	CTL            float64   `json:"ctl,omitempty"`
	TSB            float64   `json:"tsb,omitempty"`
	HRLower        int       `json:"hr_lower,omitempty"`
	HRUpper        int       `json:"hr_upper,omitempty"`
	PlanMinutes    int       `json:"plan_minutes,omitempty"`
	Intensity      string    `json:"intensity,omitempty"`
}

type SpO2 struct {
	Timestamp   time.Time `json:"timestamp"`
	Date        string    `json:"date"`
	SubType     string    `json:"sub_type,omitempty"`
	Spo2Pct     int       `json:"spo2_pct,omitempty"`
	ODI         float64   `json:"odi,omitempty"`
	ODICount    int       `json:"odi_count,omitempty"`
	Score       int       `json:"score,omitempty"`
	DecreasePct float64   `json:"spo2_decrease_pct,omitempty"`
}

type PAI struct {
	Timestamp   time.Time `json:"timestamp"`
	Date        string    `json:"date"`
	DailyPAI    float64   `json:"daily_pai"`
	TotalPAI    float64   `json:"total_pai"`
	LowPAI      float64   `json:"low_zone_pai"`
	MediumPAI   float64   `json:"medium_zone_pai"`
	HighPAI     float64   `json:"high_zone_pai"`
	LowMinutes  int       `json:"low_zone_minutes"`
	MedMinutes  int       `json:"medium_zone_minutes"`
	HighMinutes int       `json:"high_zone_minutes"`
	MaxHR       int       `json:"max_heart_rate"`
	RestHR      int       `json:"resting_heart_rate"`
	Activities  int       `json:"scorable_activities"`
}

type SkinTemperature struct {
	Timestamp time.Time `json:"timestamp"`
	Date      string    `json:"date"`
	DeltaC    *float64  `json:"delta_c,omitempty"`
	Score     *int      `json:"score,omitempty"`
	Baseline  *int      `json:"baseline,omitempty"`
	DeviceID  string    `json:"device_id,omitempty"`
}

type SportLoad struct {
	Date         string  `json:"date"`
	DailyLoad    float64 `json:"daily_load"`
	WeeklyLoad   float64 `json:"weekly_load"`
	OptimalMin   float64 `json:"optimal_min,omitempty"`
	OptimalMax   float64 `json:"optimal_max,omitempty"`
	Overreaching bool    `json:"overreaching,omitempty"`
}

type Body struct {
	Timestamp    time.Time `json:"timestamp"`
	Date         string    `json:"date"`
	WeightKg     float64   `json:"weight_kg"`
	BMI          float64   `json:"bmi,omitempty"`
	BodyFatPct   float64   `json:"body_fat_pct,omitempty"`
	MusclePct    float64   `json:"muscle_pct,omitempty"`
	WaterPct     float64   `json:"body_water_pct,omitempty"`
	BoneMassKg   float64   `json:"bone_mass_kg,omitempty"`
	VisceralFat  int       `json:"visceral_fat,omitempty"`
	BMR          int       `json:"bmr,omitempty"`
	MetabolicAge int       `json:"metabolic_age,omitempty"`
}

type Snapshot struct {
	UserID    string         `json:"user_id"`
	Dailies   []Daily        `json:"dailies"`
	Sleep     []Sleep        `json:"sleep"`
	HeartRate []HeartRate    `json:"heart_rate"`
	Workouts  []Workout      `json:"workouts"`
	Body      []Body         `json:"body"`
	FetchedAt time.Time      `json:"fetched_at"`
	Days      int            `json:"days"`
	Raw       map[string]any `json:"-"`
}

type TrendPoint struct {
	Start string  `json:"start"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

type Trend struct {
	Metric       string       `json:"metric"`
	Points       []TrendPoint `json:"points"`
	Count        int          `json:"count"`
	First        *float64     `json:"first"`
	Last         *float64     `json:"last"`
	Change       *float64     `json:"change"`
	Min          *float64     `json:"min"`
	Max          *float64     `json:"max"`
	Avg          *float64     `json:"avg"`
	SlopePerWeek *float64     `json:"slope_per_week"`
}

type CompareResult struct {
	FromDate string        `json:"from_date"`
	ToDate   string        `json:"to_date"`
	Metrics  []MetricDelta `json:"metrics"`
}

type MetricDelta struct {
	Metric string   `json:"metric"`
	From   *float64 `json:"from"`
	To     *float64 `json:"to"`
	Delta  *float64 `json:"delta"`
	Pct    *float64 `json:"pct"`
}
