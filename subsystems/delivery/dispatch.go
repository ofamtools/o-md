package delivery

import (
	"fmt"
	"path/filepath"
)

type Dispatch struct {
	files     Persistence
	transport Transport
	ledger    *Ledger
	plan      Plan
	receipt   Receipt
}

func NewDispatch(files Persistence, transport Transport, ledger string, plan Plan) (*Dispatch, error) {
	if err := validate(plan); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(plan.Path)
	if err != nil {
		return nil, err
	}
	plan.Path = filepath.Clean(path)
	return &Dispatch{files: files, transport: transport, ledger: NewLedger(files, ledger), plan: plan, receipt: NewReceipt(plan)}, nil
}
func (d *Dispatch) ItemCount() int { return len(d.plan.NoteIDs) }
func (d *Dispatch) Reconcile(existingOnly bool) error {
	found, err := d.ledger.Contains(d.receipt)
	if err != nil {
		return err
	}
	if !found && existingOnly {
		return fmt.Errorf("no local delivery receipt for %s", d.receipt.Key())
	}
	if !found {
		if err = d.Deliver(); err != nil {
			return err
		}
		if err = d.Acknowledge(); err != nil {
			return err
		}
	}
	return d.Mark()
}
func (d *Dispatch) Deliver() error     { return d.transport.Send(d.plan.Pane, d.plan.Prompt, d.plan.Now) }
func (d *Dispatch) Acknowledge() error { return d.ledger.Record(d.receipt) }
func (d *Dispatch) Mark() error {
	source, err := d.files.Read(d.plan.Path)
	if err != nil {
		return err
	}
	next, err := d.plan.Reconcile(string(source))
	if err != nil {
		return err
	}
	if next == string(source) {
		return nil
	}
	return d.files.Write(d.plan.Path, []byte(next))
}
