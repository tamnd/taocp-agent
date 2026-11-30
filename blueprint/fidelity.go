package blueprint

// FidelityRecord is records/fidelity.json. taocp fidelity run writes it from the fidelity files of taocp-lean and the record of the Lean build (spec 06.6).
type FidelityRecord struct {
	Lean  FidelitySource      `json:"lean"`
	F4    string              `json:"f4,omitempty"` // the last line of scripts/f4.py
	Nodes map[string]Fidelity `json:"nodes"`        // by the reference of the node
}

// FidelitySource is the build of taocp-lean that the checks read.
type FidelitySource struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	Built      string `json:"built,omitempty"`
}

// Fidelity is the result of the checks F1 to F7 of spec 06.6 for the statements of one node.
type Fidelity struct {
	Ref    string           `json:"ref"`
	Tag    string           `json:"tag,omitempty"`
	Kind   string           `json:"kind,omitempty"` // the kind that the statement takes, such as K3 or "K1, K2, K3"
	Lean   []string         `json:"lean"`           // the statements
	Checks map[string]Check `json:"checks"`
	Pass   bool             `json:"pass"` // F1 to F5 pass or do not apply, and F6 is signed
}

// Check is the result of one check of the battery.
type Check struct {
	State string   `json:"state"`          // one of the Check states
	By    string   `json:"by,omitempty"`   // what decided the state: lean, f4.py or reader
	Lean  []string `json:"lean,omitempty"` // the Lean theorems that do the check
	Note  string   `json:"note,omitempty"`
}

// The states of a check. CheckRead means that a person gives an argument in words and no tool checks it.
const (
	CheckPass   = "pass"
	CheckFail   = "fail"
	CheckRead   = "read"
	CheckNA     = "n/a"
	CheckNotRun = "not run"
)

// FidelityChecks are the checks of spec 06.6, in order.
var FidelityChecks = []string{"F1", "F2", "F3", "F4", "F5", "F6", "F7"}

// Passed reports whether the statement is faithful by spec 06.6: F1 to F5 pass or do not apply, and F6 is signed.
func (f Fidelity) Passed() bool {
	for _, id := range FidelityChecks[:5] {
		if s := f.Checks[id].State; s != CheckPass && s != CheckNA {
			return false
		}
	}
	return f.Checks["F6"].State == CheckPass
}
