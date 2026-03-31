package monitor

import "testing"

func TestTransitionDetector(t *testing.T) {
	tests := []struct {
		name           string
		sequence       []SpeedClass
		mbps           []int
		wantAlerts     int
		wantRecoveries int
	}{
		{
			name:           "gbe to fe alerts once",
			sequence:       []SpeedClass{SpeedGBE, SpeedFE, SpeedFE},
			mbps:           []int{1000, 100, 100},
			wantAlerts:     1,
			wantRecoveries: 0,
		},
		{
			name:           "unknown to fe alerts",
			sequence:       []SpeedClass{SpeedUnknown, SpeedFE},
			mbps:           []int{0, 100},
			wantAlerts:     1,
			wantRecoveries: 0,
		},
		{
			name:           "fe to gbe recovery",
			sequence:       []SpeedClass{SpeedFE, SpeedGBE},
			mbps:           []int{100, 1000},
			wantAlerts:     1,
			wantRecoveries: 1,
		},
		{
			name:           "stable gbe no alert",
			sequence:       []SpeedClass{SpeedGBE, SpeedGBE},
			mbps:           []int{1000, 1000},
			wantAlerts:     0,
			wantRecoveries: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTransitionDetector()
			alerts := 0
			recoveries := 0

			for i, state := range tt.sequence {
				event := d.Observe(state, tt.mbps[i])
				if event.Alert {
					alerts++
				}
				if event.Recover {
					recoveries++
				}
			}

			if alerts != tt.wantAlerts {
				t.Fatalf("alerts = %d, want %d", alerts, tt.wantAlerts)
			}
			if recoveries != tt.wantRecoveries {
				t.Fatalf("recoveries = %d, want %d", recoveries, tt.wantRecoveries)
			}
		})
	}
}

func TestClassifySpeedMbps(t *testing.T) {
	tests := []struct {
		speed int
		want  SpeedClass
	}{
		{speed: 0, want: SpeedUnknown},
		{speed: 10, want: SpeedUnknown},
		{speed: 100, want: SpeedFE},
		{speed: 1000, want: SpeedGBE},
		{speed: 2500, want: SpeedGBE},
	}

	for _, tt := range tests {
		if got := ClassifySpeedMbps(tt.speed); got != tt.want {
			t.Fatalf("ClassifySpeedMbps(%d) = %v, want %v", tt.speed, got, tt.want)
		}
	}
}
