package main

var project = details{
	programs:  []string{"cmd/t2"},
	config:    "proctor/proctor.yaml",
	race:      []string{"HOT-005", "SIG-007", "UPD-001"},
	leak:      []string{"SIG-003"},
	comeAndGo: []string{"t2"},
}
