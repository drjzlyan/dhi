package office

import "testing"

func BenchmarkFrame(b *testing.B) {
	o := New()
	s := crew(6, func(int) State { return Working })
	for b.Loop() {
		o.Set(s, 130, 32)
		o.Step()
		o.View()
	}
}
