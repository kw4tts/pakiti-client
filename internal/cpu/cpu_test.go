package cpu

import "testing"

const cpuinfo = `processor	: 0
vendor_id	: GenuineIntel
model name	: Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz
cpu MHz		: 2000.000

processor	: 1
model name	: Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz

`

func TestModel(t *testing.T) {
	if got, want := Model([]byte(cpuinfo)), "Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz"; got != want {
		t.Fatalf("Model = %q want %q", got, want)
	}
}

// sort -u in the legacy pipeline produced a stable order for heterogeneous hosts; the
// names are joined with newlines and collapsed to spaces by Strip later.
func TestModelHeterogeneous(t *testing.T) {
	in := "model name\t: b cpu\nmodel name\t: a cpu\nmodel name\t: b cpu\n"
	if got, want := Model([]byte(in)), "a cpu\nb cpu"; got != want {
		t.Fatalf("Model = %q want %q", got, want)
	}
}

func TestModelMissing(t *testing.T) {
	if got := Model([]byte("processor\t: 0\nvendor_id\t: ARM\n")); got != "" {
		t.Fatalf("Model = %q, want empty on hosts that do not report model name", got)
	}
}
