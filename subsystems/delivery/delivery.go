// Package delivery owns external dispatch and durable local acknowledgements.
package delivery

// Persistence is implemented by the documents filesystem boundary.
type Persistence interface {
	Read(string) ([]byte, error)
	Write(string, []byte) error
	WithLock(string, func() error) error
}

// Transport acknowledges a successful external dispatch.
type Transport interface {
	Send(pane, prompt string, now bool) error
}

// Plan is a delivery's input and its snapshot-aware Markdown reconciliation.
type Plan struct {
	Path      string
	NoteIDs   []string
	Prompt    string
	Pane      string
	Now       bool
	Reconcile func(string) (string, error)
}
type Delivery struct{ engine *engine }

func New(files Persistence, transport Transport, ledger string) *Delivery {
	return &Delivery{engine: newEngine(files, transport, ledger)}
}
func (d *Delivery) Send(plan Plan) (int, error)      { return d.engine.send(plan) }
func (d *Delivery) Reconcile(plan Plan) (int, error) { return d.engine.reconcile(plan) }
