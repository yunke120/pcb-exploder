module pcb-exploder

go 1.20

require (
	golang.org/x/text v0.14.0
	github.com/engelsjk/polygol v0.0.0
	github.com/engelsjk/splay-tree v0.0.1 // indirect
)

replace github.com/engelsjk/polygol => ./third_party/polygol
replace github.com/engelsjk/splay-tree => ./third_party/splay-tree
