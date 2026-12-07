package worker

import "testing"

func TestUncommentAndWithWorker(t *testing.T) {
	in := `    # [id: "emails", type: :queue, workers: []], # needs a worker: immutable -add_worker <name> -queue emails`
	got := WithWorker("emails", "My.W")(Uncomment("emails")(in))
	if got != `    [id: "emails", type: :queue, workers: [My.W]],` {
		t.Fatal(got)
	}
	if again := WithWorker("emails", "My.V")(got); again != `    [id: "emails", type: :queue, workers: [My.W, My.V]],` {
		t.Fatal(again)
	}
}
