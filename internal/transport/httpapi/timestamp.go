package httpapi

import (
	"encoding/json"
	"time"
)

const localTimestampLayout = "2006-01-02T15:04:05.999999"

// LocalTimestamp serializes a naive ISO-8601 wall-clock timestamp with no timezone suffix.
type LocalTimestamp time.Time

func NewLocalTimestamp(t time.Time) LocalTimestamp {
	return LocalTimestamp(t)
}

func NewLocalTimestampPtr(t *time.Time) *LocalTimestamp {
	if t == nil {
		return nil
	}
	value := LocalTimestamp(*t)
	return &value
}

func (t LocalTimestamp) Time() time.Time {
	return time.Time(t)
}

func (t LocalTimestamp) MarshalJSON() ([]byte, error) {
	instant := time.Time(t)
	if instant.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(instant.Format(localTimestampLayout))
}

func (t *LocalTimestamp) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*t = LocalTimestamp{}
		return nil
	}
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := time.ParseInLocation(localTimestampLayout, raw, time.Local)
	if err != nil {
		parsed, err = time.ParseInLocation("2006-01-02T15:04:05", raw, time.Local)
		if err != nil {
			return err
		}
	}
	*t = LocalTimestamp(parsed)
	return nil
}
