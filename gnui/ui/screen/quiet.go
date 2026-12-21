package screen

import (
	"zapfast/format"
	"zapfast/i18n"
	"zapfast/state"
)

// QuietLine says when quiet hours last: "Friday 18:00 – Monday 08:00", or
// "Every day, 22:00 – 07:00".
func QuietLine(q state.QuietHours) string {
	l := i18n.Current()
	var b []byte
	if q.Daily {
		b = append(b, i18n.T("Every day")...)
		b = append(b, ", "...)
	} else {
		b = append(append(b, format.WeekdayName(l, q.FromDay)...), ' ')
	}
	b = format.AppendTimeOfDay(b, int(q.From/60), int(q.From%60), format.Hour12())
	b = append(b, " – "...)
	if !q.Daily {
		b = append(append(b, format.WeekdayName(l, q.ToDay)...), ' ')
	}
	return string(format.AppendTimeOfDay(b, int(q.To/60), int(q.To%60), format.Hour12()))
}

// QuietPresetNames name state.QuietPresets.
func QuietPresetNames() [len(state.QuietPresets)]string {
	return [...]string{i18n.T("Weekends"), i18n.T("Nights")}
}
