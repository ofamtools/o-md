package delivery

import "fmt"

type engine struct {
	files     Persistence
	transport Transport
	ledger    string
}

func newEngine(files Persistence, transport Transport, ledger string) *engine {
	return &engine{files: files, transport: transport, ledger: ledger}
}
func (e *engine) send(plan Plan) (int, error)      { return e.run(plan, false) }
func (e *engine) reconcile(plan Plan) (int, error) { return e.run(plan, true) }
func (e *engine) run(plan Plan, reconcile bool) (int, error) {
	dispatch, err := NewDispatch(e.files, e.transport, e.ledger, plan)
	if err != nil {
		return 0, err
	}
	err = e.files.WithLock(e.ledger+".lock", func() error { return dispatch.Reconcile(reconcile) })
	if err != nil {
		return 0, err
	}
	return dispatch.ItemCount(), nil
}
func validate(plan Plan) error {
	if plan.Path == "" || plan.Pane == "" || len(plan.NoteIDs) == 0 {
		return fmt.Errorf("delivery needs document, pane and notes")
	}
	if plan.Reconcile == nil {
		return fmt.Errorf("delivery needs Markdown reconciliation")
	}
	return nil
}
