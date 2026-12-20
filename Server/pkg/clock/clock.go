package clock

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

type Clock int64

func (c Clock) String() string {
	return fmt.Sprintf("%02d:%02d", int64(c)/60, int64(c)%60)
}
func (c Clock) Value() (driver.Value, error) {
	return int64(c), nil
}
func (c *Clock) Scan(cl any) error {
	switch v := cl.(type) {
	case int64:
		*c = Clock(v)
		return nil
	case nil:
		*c = 0
		return nil
	}
	return fmt.Errorf("clock: khong the scan kieu %T", cl)
}
func Parse(s string) (Clock, error) {
	if s == "24:00" { // đóng cửa lúc nửa đêm; time.Parse chỉ nhận giờ 00–23
		return 24 * 60, nil
	}
	v, err := time.Parse("15:04", s)
	if err != nil {
		return 0, fmt.Errorf("Gio khong hop le")
	}
	return Clock(v.Hour()*60 + v.Minute()), nil
}
func Valid(time int64) bool {
	return 0 <= time && time <= 24*60
}
func (c Clock) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.String())
}

func (c *Clock) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := Parse(s)
	if err != nil {
		return err
	}
	*c = v
	return nil
}
