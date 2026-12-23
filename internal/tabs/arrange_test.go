package tabs_test

import (
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

func TestArrangeFillsTheSamePlaces(t *testing.T) {
	m, _ := newManager(t)
	var ids []tabs.TabID
	for range 5 {
		tab, err := m.New()
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tab.ID)
	}
	// Sessions notify from goroutines of their own, so look for the new order, not a count.
	var saw atomic.Bool
	m.SetStateObserver(func() {
		if m.Tabs()[0].ID == ids[4] {
			saw.Store(true)
		}
	})
	m.Arrange([]tabs.TabID{ids[4], ids[0], 99, ids[2], ids[0]}) // unknown and repeated ids are skipped
	m.SetStateObserver(nil)
	var got []tabs.TabID
	for _, tab := range m.Tabs() {
		got = append(got, tab.ID)
	}
	if want := []tabs.TabID{ids[4], ids[1], ids[0], ids[3], ids[2]}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	if m.Active().ID != ids[4] || !saw.Load() {
		t.Fatalf("active %d, observer told %v; want the active tab kept and the change told", m.Active().ID, saw.Load())
	}
}
