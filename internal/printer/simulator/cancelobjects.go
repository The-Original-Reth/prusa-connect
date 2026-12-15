package simulator

import (
	"encoding/json"
	"math"

	"github.com/gorilla/websocket"
)

// labelledObjects is how many objects every print file of the tree labels in
// its objects_info.
const labelledObjects = 2

// cylinderPoints is how many corners the cylinder's round outline has.
const cylinderPoints = 24

// objectsInfo is what every print file of the tree labels: a square cube and a
// round cylinder, each outline in bed millimetres as PrusaSlicer writes it.
//
//nolint:gochecknoglobals,mnd // a fixed value, built once and read-only.
var objectsInfo = func() string {
	circle := make([][2]float64, cylinderPoints)
	for i := range circle {
		angle := 2 * math.Pi * float64(i) / cylinderPoints
		circle[i] = [2]float64{
			math.Round((170+20*math.Cos(angle))*100) / 100,
			math.Round((120+20*math.Sin(angle))*100) / 100,
		}
	}

	type object struct {
		Name    string       `json:"name"`
		Polygon [][2]float64 `json:"polygon"`
	}

	encoded, _ := json.Marshal(map[string][]object{"objects": {
		{Name: "Cube", Polygon: [][2]float64{{40, 40}, {80, 40}, {80, 80}, {40, 80}}},
		{Name: "Cylinder", Polygon: circle},
	}})

	return string(encoded)
}()

// setCanceled marks one object of the running print as skipped or not, and
// reports false when nothing is printing or the id names no object.
func (p *Printer) setCanceled(kwargs map[string]any, canceled bool) bool {
	id, ok := kwargs["id"].(float64)

	p.mu.Lock()
	defer p.mu.Unlock()

	if !ok || id < 0 || int(id) >= len(p.job.canceled) || id != float64(int(id)) ||
		(p.state != statePrinting && p.state != statePaused) {
		return false
	}

	p.job.canceled[int(id)] = canceled

	return true
}

// announceCancelable sends the whole set after a print starts and after each
// cancel verb, which is when the firmware sends it: ids and flags, no names.
func (p *Printer) announceCancelable(conn *websocket.Conn, command string) error {
	if command != "START_PRINT" && command != "CANCEL_OBJECT" && command != "UNCANCEL_OBJECT" {
		return nil
	}

	p.mu.Lock()
	jobID := p.job.id
	objects := make([]any, len(p.job.canceled))
	for id, canceled := range p.job.canceled {
		objects[id] = map[string]any{"id": id, "canceled": canceled}
	}
	p.mu.Unlock()

	return p.send(conn, event{
		Event: "CANCELABLE_CHANGED", JobID: &jobID, State: p.State(),
		Data: map[string]any{"objects": objects},
	})
}
