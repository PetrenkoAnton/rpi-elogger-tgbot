package bot

import "time"

func EvaluateStatusCheck(data StatusData, current Status, now time.Time) CheckOutcome {
	if current == StatusUnknown {
		return CheckOutcome{Data: data}
	}
	if data.Status == StatusUndefined {
		return evaluateInitialCheck(data, current, now)
	}
	return evaluateRegularCheck(data, current, now)
}

func evaluateInitialCheck(data StatusData, current Status, now time.Time) CheckOutcome {
	return CheckOutcome{
		Data: StatusData{
			Status:    current,
			Timestamp: now,
		},
		Persist: true,
	}
}

func evaluateRegularCheck(data StatusData, current Status, now time.Time) CheckOutcome {
	out := CheckOutcome{Data: data}
	if current == data.Status {
		return out
	}

	updated := data
	updated.Status = current
	updated.Timestamp = now

	out.Data = updated
	out.Persist = true
	out.ChannelMessage = FormatChangeMessage(current, now.Sub(data.Timestamp))
	return out
}
