package monitor

import "fmt"

type SpeedClass int

const (
	SpeedUnknown SpeedClass = iota
	SpeedFE
	SpeedGBE
)

func (s SpeedClass) String() string {
	switch s {
	case SpeedFE:
		return "fe"
	case SpeedGBE:
		return "gbe"
	default:
		return "unknown"
	}
}

func ClassifySpeedMbps(speed int) SpeedClass {
	if speed >= 1000 {
		return SpeedGBE
	}
	if speed >= 100 {
		return SpeedFE
	}
	return SpeedUnknown
}

type Event struct {
	Alert   bool
	Recover bool
	Message string
}

type TransitionDetector struct {
	prev SpeedClass
	has  bool
}

func NewTransitionDetector() *TransitionDetector {
	return &TransitionDetector{}
}

func (t *TransitionDetector) Observe(current SpeedClass, currentMbps int) Event {
	if !t.has {
		t.prev = current
		t.has = true
		if current == SpeedFE {
			return Event{
				Alert:   true,
				Message: fmt.Sprintf("initial observed port speed is FE (%d Mbps)", currentMbps),
			}
		}
		return Event{}
	}

	event := Event{}
	if current == SpeedFE && (t.prev == SpeedGBE || t.prev == SpeedUnknown) {
		event.Alert = true
		event.Message = fmt.Sprintf("port speed downgraded to FE (%d Mbps) from %s", currentMbps, t.prev.String())
	}
	if current == SpeedGBE && t.prev == SpeedFE {
		event.Recover = true
		event.Message = fmt.Sprintf("port speed recovered to GBE (%d Mbps)", currentMbps)
	}

	t.prev = current
	return event
}
