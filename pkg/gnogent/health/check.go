package health

import (
	"database/sql"

	"github.com/innomon/agentic/pkg/gnogent/auth"
	"github.com/innomon/agentic/pkg/gnovm"
)

type DiagnosticReport struct{ Database, GnoVM, Auth, Ready bool }

func RunDiagnostics(db *sql.DB, vm *gnovm.MachineWrapper, pubKeyPath string) DiagnosticReport {
	r := DiagnosticReport{}

	if db != nil {
		_, err := db.Exec("SELECT 1")
		r.Database = err == nil
	}
	r.GnoVM = vm != nil
	_, err := auth.LoadPublicKey(pubKeyPath)
	r.Auth = err == nil
	r.Ready = r.Database && r.GnoVM && r.Auth

	return r
}
